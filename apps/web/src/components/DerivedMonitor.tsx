import { useEffect, useMemo, useState } from "react";
import {
  MedicalApiClient,
  metrics,
  recordedValue,
  watchDerived,
  signalPoints,
  temperatureRange,
  type DerivedDevice,
  type DerivedRecord,
  type SignalPoint,
} from "@medical/shared";
import { SignalChart } from "./SignalChart";
const aha =
  "https://www.heart.org/en/healthy-living/exercise-and-physical-activity/fitness-basics/target-heart-rates";
const panel = "rounded border border-slate-700 bg-slate-900 px-3 py-2";
export function DerivedMonitor() {
  const client = useMemo(
    () =>
      new MedicalApiClient(
        import.meta.env.VITE_API_URL?.toString() || "http://localhost:8080",
      ),
    [],
  );
  const [devices, setDevices] = useState<DerivedDevice[]>([]),
    [selected, setSelected] = useState("");
  const [data, setData] = useState({
    latest: [] as DerivedRecord[],
    waves: [] as DerivedRecord[],
    session: "",
    trends: [] as DerivedRecord[],
    events: [] as DerivedRecord[],
  });
  const [status, setStatus] = useState("connecting"),
    [error, setError] = useState(""),
    [now, setNow] = useState(Date.now());
  const [view, setView] = useState("Monitoring"),
    [seconds, setSeconds] = useState(10),
    [red, setRed] = useState(false);
  const [gains, setGains] = useState({ ecg: 500, ppg: 1000 }),
    [fit, setFit] = useState<Record<string, [number, number]> | null>(null);
  const [frozen, setFrozen] = useState<typeof data | null>(null);
  const [tempRange, setTempRange] = useState<[number, number] | undefined>();
  useEffect(() => {
    let disposed = false;
    const load = () =>
      client
        .listDerivedDevices()
        .then((d) => {
          if (!disposed) {
            setDevices(d);
            setSelected((prev) => prev || d[0]?.device_id || "");
          }
        })
        .catch((e) => {
          if (!disposed) setError(String(e));
        });
    void load();
    const timer = setInterval(() => void load(), 5000),
      tick = setInterval(() => setNow(Date.now()), 1000);
    return () => {
      disposed = true;
      clearInterval(timer);
      clearInterval(tick);
    };
  }, [client]);
  useEffect(() => {
    setFrozen(null);
    setTempRange(undefined);
    setFit(null);
    setData({ latest: [], waves: [], session: "", trends: [], events: [] });
    if (!selected) return;
    return watchDerived(
      client,
      selected,
      (latest, waves, session) =>
        setData((prev) => ({ ...prev, latest, waves, session })),
      (s) => {
        if (["open", "closed", "connecting"].includes(s)) setStatus(s);
        else setError(s);
      },
      (trends, events) => setData((prev) => ({ ...prev, trends, events })),
    );
  }, [client, selected]);
  useEffect(() => {
    setFrozen(null);
    setTempRange(undefined);
    setFit(null);
  }, [data.session]);
  const shown = frozen?.session === data.session ? frozen : data;
  useEffect(() => {
    const values = shown.trends
      .filter(
        (r) =>
          r.metric === "contact_temperature" &&
          r.state === "usable" &&
          r.value !== null,
      )
      .map((r) => r.value!);
    if (values.length) setTempRange((prev) => temperatureRange(values, prev));
  }, [shown.trends]);
  const end = shown.waves.reduce(
      (t, r) => (BigInt(r.end_us) > t ? BigInt(r.end_us) : t),
      0n,
    ),
    start =
      end > BigInt(seconds) * 1000000n ? end - BigInt(seconds) * 1000000n : 0n;
  const trendEnd = shown.trends.reduce(
      (t, r) => (BigInt(r.end_us) > t ? BigInt(r.end_us) : t),
      0n,
    ),
    trendStart = trendEnd > 300000000n ? trendEnd - 300000000n : 0n;
  const diagnostic = view === "Diagnostics";
  const signals = useMemo(
    () => ({
      ecg: signalPoints(shown.waves, "ecg", !diagnostic),
      ir: signalPoints(shown.waves, "ir", !diagnostic),
      red: signalPoints(shown.waves, "red", !diagnostic),
    }),
    [shown.waves, diagnostic],
  );
  const device = devices.find(
    (d) => d.device_id === selected && d.session_id === data.session,
  );
  const delivery = device?.last_raw_received_at
    ? `${Math.max(0, Math.floor((now - Date.parse(device.last_raw_received_at)) / 1000))}s since batch receipt`
    : "Batch receipt unknown";
  const range = (channel: "ecg" | "ir" | "red"): [number, number] => {
    if (!diagnostic)
      return channel === "ecg"
        ? [-gains.ecg, gains.ecg]
        : [-gains.ppg, gains.ppg];
    return fit?.[channel] ?? [0, channel === "ecg" ? 4095 : 262143];
  };
  const trendPoints = (metric: string): SignalPoint[] => {
    let previous: DerivedRecord | undefined;
    return shown.trends
      .filter((r) => r.metric === metric)
      .map((r) => {
        const move =
          !previous ||
          previous.state !== "usable" ||
          r.state !== "usable" ||
          previous.segment !== r.segment ||
          BigInt(r.end_us) - BigInt(previous.end_us) > 2500000n;
        previous = r;
        return {
          t: r.end_us,
          value: r.state === "usable" ? (r.value ?? NaN) : NaN,
          raw: r.value ?? NaN,
          move,
          warmup: false,
          clipped: false,
          leadsOff: false,
          segment: r.segment,
        };
      })
      .filter((p) => Number.isFinite(p.value));
  };
  return (
    <main className="mx-auto max-w-6xl p-3 sm:p-6 text-slate-200">
      <header className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold">Raw-derived monitoring</h1>
          <p className="text-sm text-slate-400">
            Experimental engineering measurements · Browser connection: {status}
          </p>
        </div>
        <label>
          Device{" "}
          <select
            className={panel}
            value={selected}
            onChange={(e) => setSelected(e.target.value)}
          >
            <option value="">Select a device</option>
            {devices.map((d) => (
              <option key={d.device_id}>{d.device_id}</option>
            ))}
          </select>
        </label>
      </header>
      <p className="mb-3 break-all text-xs text-slate-400">
        Session: {data.session || "--"} · Batch delivery: {delivery} ·
        Acquisition end: {device?.acquisition_end_us ?? "unknown"} µs
      </p>
      {error && (
        <p className="mb-3 text-sm text-amber-300">History recovery: {error}</p>
      )}
      {!devices.length && (
        <p>No processed raw devices yet. Waiting for acquisition data.</p>
      )}
      <section className="mb-6 grid gap-4 sm:grid-cols-3">
        {metrics.map(([metric, label]) => {
          const record = data.latest.find((r) => r.metric === metric),
            display = recordedValue(record);
          return (
            <article
              className="rounded-xl border border-slate-800 bg-slate-900 p-4"
              key={metric}
            >
              <h2>{label}</h2>
              <p className="mt-3 text-xs text-slate-400">Latest recorded</p>
              <p className="mb-3 text-3xl">
                {display.value}{" "}
                <small className="text-sm">
                  {record?.unit ||
                    (metric === "contact_temperature" ? "°C" : "bpm")}
                </small>
              </p>
              <p className="text-xs text-slate-400">
                Quality: {display.status}
              </p>
              <p className="mt-2 text-xs text-slate-400">
                Delivery: {delivery}
              </p>
              {metric !== "contact_temperature" && (
                <a
                  className="mt-3 block text-xs text-sky-300 underline"
                  href={aha}
                  target="_blank"
                  rel="noreferrer"
                >
                  Adults at rest: 60–100 bpm
                </a>
              )}
            </article>
          );
        })}
      </section>
      <div className="mb-4 flex flex-wrap items-center gap-2">
        {["Monitoring", "Diagnostics"].map((v) => (
          <button
            className={panel}
            aria-pressed={view === v}
            key={v}
            onClick={() => setView(v)}
          >
            {v}
          </button>
        ))}
        <label>
          Waveform window{" "}
          <select
            className={panel}
            value={seconds}
            onChange={(e) => setSeconds(Number(e.target.value))}
          >
            <option value={10}>10 seconds</option>
            <option value={5}>5 seconds</option>
          </select>
        </label>
        <button
          className={panel}
          onClick={() => setFrozen(frozen ? null : data)}
        >
          {frozen ? "Resume charts" : "Pause charts"}
        </button>
        {diagnostic ? (
          <button
            className={panel}
            onClick={() => {
              const ranges: Record<string, [number, number]> = {};
              for (const channel of ["ecg", "ir", "red"] as const) {
                const values = signals[channel]
                  .filter((p) => BigInt(p.t) >= start && BigInt(p.t) <= end)
                  .map((p) => p.value);
                if (values.length) {
                  const lo = Math.min(...values),
                    hi = Math.max(...values),
                    pad = Math.max(1, (hi - lo) * 0.05);
                  ranges[channel] = [lo - pad, hi + pad];
                }
              }
              setFit(ranges);
            }}
          >
            Fit visible data
          </button>
        ) : (
          <label>
            <input
              type="checkbox"
              checked={red}
              onChange={(e) => setRed(e.target.checked)}
            />{" "}
            Red overlay
          </label>
        )}
      </div>
      {frozen && (
        <p className="mb-3 text-sm text-amber-300">
          Charts paused · delivery and latest recorded measurements continue
          updating
        </p>
      )}
      {!diagnostic && (
        <div className="mb-3 flex flex-wrap gap-3">
          {(["ecg", "ppg"] as const).map((c) => (
            <div key={c}>
              {c.toUpperCase()} ±{gains[c]} counts{" "}
              <button
                className={panel}
                onClick={() => setGains((g) => ({ ...g, [c]: g[c] * 2 }))}
              >
                Gain ×0.5
              </button>{" "}
              <button
                className={panel}
                onClick={() =>
                  setGains((g) => ({ ...g, [c]: Math.max(0.01, g[c] / 2) }))
                }
              >
                Gain ×2
              </button>
            </div>
          ))}
        </div>
      )}
      {(diagnostic
        ? (["ecg", "ir", "red"] as const)
        : (["ecg", "ir"] as const)
      ).map((channel) => (
        <SignalChart
          key={channel}
          title={`${channel === "ecg" ? "ECG" : `PPG ${channel.toUpperCase()}`} · ${diagnostic ? "original counts" : "baseline-removed counts"}`}
          points={signals[channel]}
          overlay={!diagnostic && channel === "ir" && red ? signals.red : []}
          range={range(channel)}
          start={start}
          end={end}
          events={shown.events.filter(
            (e) => e.metric === (channel === "ecg" ? "ecg_event" : "ppg_event"),
          )}
          empty={
            channel === "ecg"
              ? `Waiting for ECG waveform · ${recordedValue(data.latest.find((r) => r.metric === "ecg_heart_rate")).status}`
              : "Waiting for optical waveform"
          }
        />
      ))}
      <p className="mb-4 text-xs text-slate-400">
        {diagnostic
          ? "Raw ADC/optical counts have no universal human-normal range. Yellow dashed lines mark gaps and segment starts."
          : "Display baseline: trailing one-second mean, reset at gaps and segment changes. No calibrated voltage or SpO₂ is inferred."}{" "}
        Hover or touch charts to inspect original full-resolution samples and
        acquisition timestamps.
      </p>
      <h2 className="mb-3 text-lg">Five-minute acquisition trends</h2>
      {metrics.map(([metric, label]) => (
        <SignalChart
          key={metric}
          title={label}
          points={trendPoints(metric)}
          range={
            metric === "contact_temperature"
              ? (tempRange ?? [34, 38])
              : [0, 200]
          }
          start={trendStart}
          end={trendEnd}
          reference={metric !== "contact_temperature"}
          unit={metric === "contact_temperature" ? "°C" : "bpm"}
          empty={`No usable recorded trend in this window · ${recordedValue(shown.latest.find((r) => r.metric === metric)).status}`}
        />
      ))}
      <p className="mb-3 text-sm text-slate-400">
        Rate bands:{" "}
        <a className="text-sky-300 underline" href={aha}>
          Adults at rest: 60–100 bpm (American Heart Association)
        </a>
        . Informational references only; they do not trigger alerts or label
        health status.
      </p>
      <p className="text-sm text-slate-400">
        General body-temperature reference: approximately 36.1–37.2°C; varies
        with person and measurement conditions.{" "}
        <a
          className="text-sky-300 underline"
          href="https://medlineplus.gov/ency/article/001982.htm"
        >
          MedlinePlus
        </a>
        . This contact-sensor reading is not directly comparable. No
        normal/abnormal temperature band is applied.
      </p>
    </main>
  );
}
