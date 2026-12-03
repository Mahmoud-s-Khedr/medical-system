import type { DerivedRecord, RawSample } from "./types";

export function recordedValue(r?: DerivedRecord): {
  value: string;
  status: string;
} {
  if (!r) return { value: "--", status: "Waiting for a recorded measurement" };
  return {
    value:
      r.state === "usable" && r.value !== null
        ? r.value.toFixed(r.unit === "°C" ? 2 : 0)
        : "--",
    status: `${r.state.replaceAll("_", " ")} · ${r.reasons.map((s) => s.replaceAll("_", " ")).join(", ") || "signal usable"} · ${r.observed_at ? `Acquired ${r.observed_at}` : "Acquisition age unknown"}`,
  };
}
export function mergeTrends(
  current: DerivedRecord[],
  incoming: DerivedRecord[],
): DerivedRecord[] {
  const buckets = new Map<string, DerivedRecord>();
  for (const r of [...current, ...incoming]) {
    const key = `${r.metric}/${BigInt(r.end_us) / 1000000n}`;
    const prev = buckets.get(key);
    if (
      !prev ||
      BigInt(r.end_us) > BigInt(prev.end_us) ||
      (r.end_us === prev.end_us && r.id > prev.id)
    )
      buckets.set(key, r);
  }
  const rows = [...buckets.values()].sort((a, b) =>
    BigInt(a.end_us) < BigInt(b.end_us)
      ? -1
      : BigInt(a.end_us) > BigInt(b.end_us)
        ? 1
        : a.id - b.id,
  );
  const end = rows.length ? BigInt(rows[rows.length - 1].end_us) : 0n;
  return rows.filter((r) => BigInt(r.end_us) >= end - 300000000n);
}
export interface SignalPoint {
  t: string;
  value: number;
  raw: number;
  move: boolean;
  warmup: boolean;
  clipped: boolean;
  leadsOff: boolean;
  leadFlags?: number;
  segment: string;
}
export function signalPoints(
  chunks: DerivedRecord[],
  channel: "ecg" | "ir" | "red",
  baseline = true,
): SignalPoint[] {
  const kind = channel === "ecg" ? "ecg" : "ppg";
  const unique = new Map<string, RawSample>();
  for (const chunk of chunks)
    for (const s of chunk.samples ?? [])
      if (s.type === kind) unique.set(`${s.segment}/${s.t_us}`, s);
  const samples = [...unique.values()].sort((a, b) =>
    BigInt(a.t_us) < BigInt(b.t_us)
      ? -1
      : BigInt(a.t_us) > BigInt(b.t_us)
        ? 1
        : 0,
  );
  let window: { t: bigint; value: number }[] = [],
    head = 0,
    sum = 0,
    start = 0n;
  return samples.map((s, i) => {
    const t = BigInt(s.t_us),
      prev = samples[i - 1];
    const move =
      !prev ||
      s.segment !== prev.segment ||
      t - BigInt(prev.t_us) > (kind === "ecg" ? 6000n : 30000n) ||
      !!s.leads_off ||
      !!prev.leads_off;
    if (move) {
      window = [];
      head = 0;
      sum = 0;
      start = t;
    }
    const raw = (channel === "ecg" ? s.adc : s[channel]) ?? 0;
    window.push({ t, value: raw });
    sum += raw;
    while (head < window.length && t - window[head].t >= 1000000n)
      sum -= window[head++].value;
    const value = baseline ? raw - sum / (window.length - head) : raw;
    return {
      t: s.t_us,
      raw,
      value,
      move,
      warmup: baseline && t - start < 1000000n,
      clipped: raw <= 0 || raw >= (kind === "ecg" ? 4095 : 262143),
      leadsOff: !!s.leads_off,
      leadFlags: s.leads_off ?? 0,
      segment: s.segment,
    };
  });
}
// Keep first/last/min/max in each bucket and every discontinuity boundary.
export function extremaPoints<T extends { value: number; move: boolean }>(
  points: T[],
  budget = 800,
): T[] {
  if (points.length <= budget) return points;
  const indices = new Set<number>();
  const width = Math.max(
    1,
    Math.ceil(points.length / Math.max(1, Math.floor(budget / 4))),
  );
  for (let start = 0; start < points.length; start += width) {
    const end = Math.min(points.length, start + width);
    let min = start,
      max = start;
    for (let i = start; i < end; i++) {
      if (points[i].value < points[min].value) min = i;
      if (points[i].value > points[max].value) max = i;
      if (points[i].move) {
        indices.add(i);
        if (i) indices.add(i - 1);
      }
    }
    for (const i of [start, end - 1, min, max]) indices.add(i);
  }
  return [...indices].sort((a, b) => a - b).map((i) => points[i]);
}
export function temperatureRange(
  values: number[],
  previous?: [number, number],
): [number, number] {
  if (!values.length) return previous ?? [34, 38];
  const low = Math.min(...values) - 1,
    high = Math.max(...values) + 1;
  const center = (low + high) / 2,
    half = Math.max(2, (high - low) / 2);
  return previous
    ? [Math.min(previous[0], low), Math.max(previous[1], high)]
    : [center - half, center + half];
}
