const { test } = require("node:test");
const assert = require("node:assert/strict");
const {
  currentValue,
  mergeChunks,
  mergeMeasurements,
  trace,
  watchDerived,
} = require(process.env.SHARED_TEST_BUILD + "/derived.js");
const record = (extra = {}) => ({
  id: 1,
  device_id: "A",
  session_id: "a",
  processor_version: "v1",
  metric: "ecg_heart_rate",
  state: "usable",
  reasons: [],
  value: 72,
  unit: "bpm",
  start_us: "9007199254740993",
  end_us: "9007199254740993",
  observed_at: null,
  samples: [],
  ...extra,
});
test("freshness separates source age from delivery and processing time", () => {
  assert.equal(currentValue(record()).value, "--");
  assert.match(currentValue(record()).status, /History/);
  const now = Date.now();
  assert.equal(
    currentValue(
      record({ observed_at: new Date(now - 1000).toISOString() }),
      now,
    ).value,
    "72",
  );
  assert.equal(
    currentValue(
      record({ observed_at: new Date(now - 5001).toISOString() }),
      now,
    ).value,
    "--",
  );
  assert.equal(
    currentValue(
      record({
        state: "unavailable",
        observed_at: new Date(now).toISOString(),
      }),
      now,
    ).value,
    "--",
  );
});
test("REST/WS identity reconciliation and bounded waveform buffer", () => {
  const old = record(),
    newer = record({ id: 2, value: 75 });
  assert.deepEqual(mergeMeasurements([newer], [old]), [newer]);
  assert.equal(mergeChunks([old], [old]).length, 1);
  const rows = Array.from({ length: 1500 }, (_, i) =>
    record({ id: i, end_us: String(9007199254740993n + BigInt(i) * 20000n) }),
  );
  assert.ok(mergeChunks([], rows).length <= 501);
});
test("trace uses unsigned relative time and breaks across missing samples and segments", () => {
  const t = 9007199254740993n;
  const samples = [0, 2000, 12000, 14000].map((d, i) => ({
    type: "ecg",
    adc: 2000 + i,
    t_us: String(t + BigInt(d)),
    segment: i === 3 ? "2" : "1",
  }));
  const p = trace([record({ samples })], "ecg", 800);
  assert.equal(p.length, 4);
  assert.equal(p[0].move, true);
  assert.equal(p[1].move, false);
  assert.equal(p[2].move, true);
  assert.equal(p[3].move, true);
  assert.equal(p[3].x, 1);
});
test("device cleanup ignores in-flight REST responses", async () => {
  let resolve;
  let updates = 0;
  let stopped = false;
  const client = {
    listDerivedDevices: () => new Promise((r) => (resolve = r)),
    getWaveforms: async () => [],
    connectStream: () => () => {
      stopped = true;
    },
  };
  const stop = watchDerived(
    client,
    "A",
    () => updates++,
    () => {},
  );
  stop();
  resolve([{ device_id: "A", session_id: "a", latest: [record()] }]);
  await new Promise((r) => setTimeout(r, 0));
  assert.equal(updates, 0);
  assert.equal(stopped, true);
});
test("reconnect recovers REST state without overwriting newer socket identities, and clears sessions", async () => {
  const flush = () => new Promise(setImmediate);
  let onMessage, onStatus;
  let session = "a",
    snapshotID = 1;
  let output;
  const client = {
    listDerivedDevices: async () => [
      {
        device_id: "A",
        session_id: session,
        processor_version: "v1",
        latest: [record({ id: snapshotID, session_id: session })],
      },
    ],
    getWaveforms: async () => [record({ id: snapshotID, session_id: session })],
    connectStream: (message, status) => {
      onMessage = message;
      onStatus = status;
      return () => {};
    },
  };
  const stop = watchDerived(
    client,
    "A",
    (latest, waves, s) => (output = { latest, waves, session: s }),
    () => {},
  );
  try {
    await flush();
    assert.equal(output.latest[0].id, 1);
    onMessage({
      type: "derived_measurement",
      data: record({ id: 5, value: 85 }),
    });
    assert.equal(output.latest[0].id, 5);
    snapshotID = 2;
    onStatus("open");
    await flush();
    assert.equal(output.latest[0].id, 5);
    session = "b";
    snapshotID = 6;
    onStatus("open");
    await flush();
    assert.equal(output.session, "b");
    assert.equal(output.latest[0].id, 6);
    assert.ok(output.waves.every((r) => r.session_id === "b"));
    onMessage({
      type: "derived_measurement",
      data: record({ id: 7, session_id: "a" }),
    });
    await flush();
    assert.equal(output.session, "b");
    assert.equal(output.latest[0].id, 6);
  } finally {
    stop();
  }
});
test("waveform failures preserve summaries, switch sessions, and allow streaming and retry", async () => {
  const flush = () => new Promise(setImmediate);
  let onMessage, onStatus, output;
  let session = "a",
    fail = true;
  const statuses = [];
  const client = {
    listDerivedDevices: async () => [
      {
        device_id: "A",
        session_id: session,
        processor_version: "v1",
        latest: [record({ session_id: session })],
      },
    ],
    getWaveforms: async () => {
      if (fail) throw new Error("HTTP 413");
      return [record({ session_id: session })];
    },
    connectStream: (message, status) => {
      onMessage = message;
      onStatus = status;
      return () => {};
    },
  };
  const stop = watchDerived(
    client,
    "A",
    (latest, waves, s) => (output = { latest, waves, session: s }),
    (s) => statuses.push(s),
  );
  try {
    await flush();
    assert.equal(output.session, "a");
    assert.equal(output.latest[0].value, 72);
    assert.deepEqual(output.waves, []);
    assert.match(statuses.at(-1), /413/);
    onMessage({
      type: "derived_measurement",
      data: record({ id: 2, value: 85 }),
    });
    assert.equal(output.latest[0].value, 85);
    onMessage({ type: "waveform_chunk", data: record({ id: 2 }) });
    assert.equal(output.waves.length, 1);
    session = "b";
    onStatus("open");
    await flush();
    assert.equal(output.session, "b");
    assert.deepEqual(output.waves, []);
    assert.equal(output.latest[0].session_id, "b");
    onMessage({
      type: "derived_measurement",
      data: record({ id: 3, session_id: "b", value: 90 }),
    });
    assert.equal(output.latest[0].value, 90);
    fail = false;
    onStatus("open");
    await flush();
    assert.equal(output.waves[0].session_id, "b");
    assert.equal(output.latest[0].value, 90);
  } finally {
    stop();
  }
});
test("alert client encodes optional device filter and preserves global queries", async () => {
  const { MedicalApiClient } = require(
    process.env.SHARED_TEST_BUILD + "/client.js",
  );
  const original = global.fetch;
  const urls = [];
  global.fetch = async (url) => {
    urls.push(new URL(url));
    return { ok: true, json: async () => [] };
  };
  try {
    const client = new MedicalApiClient("http://localhost:8080");
    await client.listAlerts(20, "device & one");
    await client.listAlerts(30);
    assert.equal(urls[0].searchParams.get("device_id"), "device & one");
    assert.equal(urls[0].searchParams.get("limit"), "20");
    assert.equal(urls[1].searchParams.has("device_id"), false);
  } finally {
    global.fetch = original;
  }
});

const {
  recordedValue,
  signalPoints,
  extremaPoints,
  mergeTrends,
  temperatureRange,
} = require(process.env.SHARED_TEST_BUILD + "/monitoring.js");
test("web recorded values survive unknown or old age; unavailable never falls back and absent temperature is not zero", () => {
  assert.equal(recordedValue(record()).value, "72");
  assert.equal(
    recordedValue(record({ observed_at: "2000-01-01T00:00:00Z" })).value,
    "72",
  );
  assert.equal(
    recordedValue(record({ state: "unavailable", value: 72 })).value,
    "--",
  );
  assert.equal(
    recordedValue(record({ metric: "contact_temperature", value: null })).value,
    "--",
  );
  assert.match(recordedValue(record()).status, /Acquisition age unknown/);
});
test("display baseline resets at gaps and segments, deduplicates chunks and preserves full timestamps and clipping", () => {
  const origin = 18446744073700000000n;
  const samples = Array.from({ length: 600 }, (_, i) => ({
    type: "ecg",
    adc: 2000,
    t_us: String(origin + BigInt(i) * 2000n),
    segment: "1",
  }));
  samples.push(
    { type: "ecg", adc: 4095, t_us: String(origin + 2000000n), segment: "1" },
    { type: "ecg", adc: 3000, t_us: String(origin + 2002000n), segment: "2" },
    {
      type: "ecg",
      adc: 0,
      t_us: String(origin + 2004000n),
      segment: "2",
      leads_off: 1,
    },
  );
  const rows = signalPoints([record({ samples }), record({ samples })], "ecg");
  assert.equal(rows.length, samples.length);
  assert.ok(rows.slice(0, 600).every((p) => p.value === 0));
  assert.equal(rows[599].warmup, false);
  assert.equal(rows[600].move, true);
  assert.equal(rows[600].value, 0);
  assert.equal(rows[600].clipped, true);
  assert.equal(rows[600].warmup, true);
  assert.equal(rows[601].value, 0);
  assert.equal(rows[601].move, true);
  assert.equal(rows[602].leadsOff, true);
  assert.equal(rows[600].t, String(origin + 2000000n));
  const raw = signalPoints([record({ samples })], "ecg", false);
  assert.equal(raw[600].value, 4095);
});
test("extrema drawing retains narrow peaks, troughs and both sides of discontinuities", () => {
  const points = Array.from({ length: 10000 }, (_, i) => ({
    value: i === 123 ? 1000 : i === 127 ? -500 : 0,
    move: i === 501,
    t: String(i),
  }));
  const drawn = extremaPoints(points, 100);
  assert.ok(drawn.includes(points[123]));
  assert.ok(drawn.includes(points[127]));
  assert.ok(drawn.includes(points[500]));
  assert.ok(drawn.includes(points[501]));
  assert.ok(drawn.length < 110);
});
test("five-minute trend merge preserves unsigned precision, newest unavailable result, duplicates and limits", () => {
  const t = 18446744073000000000n;
  const rows = Array.from({ length: 400 }, (_, i) =>
    record({ id: i, end_us: String(t + BigInt(i) * 1000000n) }),
  );
  const newest = record({
    id: 500,
    end_us: rows.at(-1).end_us,
    state: "unavailable",
    value: null,
  });
  const merged = mergeTrends(rows, [newest, newest]);
  assert.equal(merged.length, 301);
  assert.equal(merged.at(-1).state, "unavailable");
});
test("temperature range starts with padding and minimum span, then expands without shrinking", () => {
  assert.deepEqual(temperatureRange([36]), [34, 38]);
  assert.deepEqual(temperatureRange([36.1], [34, 38]), [34, 38]);
  assert.deepEqual(temperatureRange([40], [34, 38]), [34, 41]);
});

test("web history recovers full trends on reconnect, merges socket state and clears sessions", async () => {
  const flush = () => new Promise(setImmediate);
  let onMessage, onStatus, history;
  let session = "a";
  const durations = [];
  const client = {
    listDerivedDevices: async () => [
      {
        device_id: "A",
        session_id: session,
        processor_version: "v1",
        latest: [record({ session_id: session })],
      },
    ],
    getWaveforms: async () => [record({ session_id: session })],
    getTrends: async (_, q) => {
      durations.push(q.duration_us);
      return [record({ session_id: session })];
    },
    getDerivedHistory: async (_, kind, q) => {
      assert.equal(kind, "events");
      assert.ok(BigInt(q.start_us) <= BigInt(q.end_us));
      return [
        record({ session_id: session, metric: "ecg_event", end_us: q.end_us }),
      ];
    },
    connectStream: (m, s) => {
      onMessage = m;
      onStatus = s;
      return () => {};
    },
  };
  const stop = watchDerived(
    client,
    "A",
    () => {},
    () => {},
    (trends, events) => (history = { trends, events }),
  );
  try {
    await flush();
    assert.equal(durations[0], "300000000");
    assert.equal(history.events[0].end_us, "9007199254740993");
    onMessage({
      type: "derived_measurement",
      data: record({ id: 20, value: null, state: "unavailable" }),
    });
    assert.equal(history.trends.at(-1).state, "unavailable");
    onStatus("open");
    await flush();
    assert.equal(durations.at(-1), "300000000");
    assert.equal(history.trends.at(-1).id, 20);
    session = "b";
    onStatus("open");
    await flush();
    assert.ok(history.trends.every((r) => r.session_id === "b"));
    assert.ok(history.events.every((r) => r.session_id === "b"));
  } finally {
    stop();
  }
});

test("optical display retains pulse variation across large baselines and resets at missing samples", () => {
  const t = 9007199254740993n;
  const samples = Array.from({ length: 220 }, (_, i) => ({
    type: "ppg",
    segment: "1",
    t_us: String(t + BigInt(i) * 10000n),
    ir: 180000 + Math.round(100 * Math.sin(i / 4)),
    red: 150000,
  }));
  samples.push({
    type: "ppg",
    segment: "1",
    t_us: String(t + 3000000n),
    ir: 240000,
    red: 220000,
  });
  const rows = signalPoints([record({ samples })], "ir");
  assert.ok(Math.max(...rows.slice(100, 200).map((p) => p.value)) > 80);
  assert.ok(Math.min(...rows.slice(100, 200).map((p) => p.value)) < -80);
  assert.equal(rows.at(-1).value, 0);
  assert.equal(rows.at(-1).warmup, true);
  assert.equal(rows.at(-1).move, true);
});
