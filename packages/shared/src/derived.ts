import { mergeTrends } from "./monitoring";
import type { DerivedDevice, DerivedRecord, RawSample } from "./types";
import type { MedicalApiClient } from "./client";

export const metrics = [
  ["ecg_heart_rate", "ECG heart rate"],
  ["optical_pulse_rate", "Optical pulse rate"],
  ["contact_temperature", "Contact temperature"],
] as const;

export function currentValue(
  record: DerivedRecord | undefined,
  now = Date.now(),
): { value: string; status: string } {
  if (!record) return { value: "--", status: "Waiting for data" };
  const age = record.observed_at
    ? Math.max(0, now - Date.parse(record.observed_at))
    : null;
  const freshness =
    age === null
      ? "History · acquisition age unknown"
      : `${(age / 1000).toFixed(0)}s old${age > 5000 ? " · stale" : ""}`;
  return {
    value:
      age !== null &&
      age <= 5000 &&
      record.state === "usable" &&
      record.value !== null
        ? record.value.toFixed(record.unit === "°C" ? 2 : 0)
        : "--",
    status: `${record.state} · ${record.reasons.join(", ") || "signal usable"} · ${freshness}${age === null && record.value !== null ? ` · recorded ${record.value.toFixed(2)} ${record.unit}` : ""}`,
  };
}

export function mergeMeasurements(
  current: DerivedRecord[],
  incoming: DerivedRecord[],
): DerivedRecord[] {
  const byMetric = new Map(current.map((r) => [r.metric, r]));
  for (const r of incoming) {
    const previous = byMetric.get(r.metric);
    if (!previous || r.id > previous.id) byMetric.set(r.metric, r);
  }
  return [...byMetric.values()];
}
export function mergeChunks(
  current: DerivedRecord[],
  incoming: DerivedRecord[],
): DerivedRecord[] {
  const byID = new Map(current.map((r) => [r.id, r]));
  for (const r of incoming) byID.set(r.id, r);
  const chunks = [...byID.values()].sort((a, b) => a.id - b.id);
  if (!chunks.length) return [];
  const end = chunks.reduce(
    (t, r) => (BigInt(r.end_us) > t ? BigInt(r.end_us) : t),
    0n,
  );
  return chunks.filter((r) => BigInt(r.end_us) + 10000000n >= end).slice(-1000);
}

// REST is authoritative on initial load and every reconnect. A request generation
// isolates device/session changes and prevents old asynchronous responses leaking.
export function watchDerived(
  client: MedicalApiClient,
  device: string,
  onData: (
    latest: DerivedRecord[],
    waves: DerivedRecord[],
    session: string,
  ) => void,
  onStatus: (status: string) => void,
  onHistory?: (trends: DerivedRecord[], events: DerivedRecord[]) => void,
): () => void {
  let disposed = false,
    generation = 0,
    session = "",
    latest: DerivedRecord[] = [],
    waves: DerivedRecord[] = [],
    trends: DerivedRecord[] = [],
    events: DerivedRecord[] = [];
  let fullHistory = true;
  const emit = () => {
    if (!disposed) {
      onData(latest, waves, session);
      onHistory?.(trends, events);
    }
  };
  let refreshing = false,
    refreshAgain = false;
  const refresh = async () => {
    if (refreshing) {
      refreshAgain = true;
      return;
    }
    refreshing = true;
    const token = ++generation;
    try {
      const devices = await client.listDerivedDevices();
      if (disposed || token !== generation) return;
      const d = devices.find((d) => d.device_id === device);
      if (!d) {
        latest = [];
        waves = [];
        session = "";
        trends = [];
        events = [];
        fullHistory = true;
        emit();
        return;
      }
      const sameSession = session === d.session_id;
      session = d.session_id;
      latest = mergeMeasurements(
        d.latest,
        sameSession
          ? latest.filter((r) => r.processor_version === d.processor_version)
          : [],
      );
      if (!sameSession) {
        waves = [];
        trends = [];
        events = [];
        fullHistory = true;
      }
      // Measurements and the active session remain available even if waveform
      // recovery fails. Later refreshes retry waveforms independently.
      emit();
      if (onHistory) {
        const full = fullHistory;
        try {
          const rows = await client.getTrends(device, {
            session_id: session,
            processor_version: d.processor_version,
            duration_us: full ? "300000000" : "10000000",
          });
          if (disposed || token !== generation) return;
          trends = mergeTrends(trends, rows);
          fullHistory = false;
          emit();
        } catch (error) {
          if (!disposed) onStatus(String(error));
        }
      }
      const chunks = await client.getWaveforms(device, {
        session_id: d.session_id,
        processor_version: d.processor_version,
      });
      if (disposed || token !== generation) return;
      waves = mergeChunks(waves, chunks);
      emit();
      if (onHistory && waves.length) {
        const end = waves.reduce(
          (t, r) => (BigInt(r.end_us) > t ? BigInt(r.end_us) : t),
          0n,
        );
        const start = end > 10000000n ? end - 10000000n : 0n;
        let after = 0;
        const recovered: DerivedRecord[] = [];
        for (;;) {
          const page = await client.getDerivedHistory(device, "events", {
            session_id: session,
            processor_version: d.processor_version,
            start_us: String(start),
            end_us: String(end),
            after_id: after,
            limit: 1000,
          });
          if (disposed || token !== generation) return;
          recovered.push(...page);
          if (page.length < 1000) break;
          after = page[page.length - 1].id;
        }
        events = recovered;
        emit();
      }
    } catch (error) {
      if (!disposed) onStatus(String(error));
    } finally {
      refreshing = false;
      if (refreshAgain && !disposed) {
        refreshAgain = false;
        void refresh();
      }
    }
  };
  void refresh();
  const stop = client.connectStream(
    (msg) => {
      if (msg.type !== "derived_measurement" && msg.type !== "waveform_chunk")
        return;
      const r = msg.data;
      if (r.device_id !== device) return;
      if (r.session_id !== session) {
        void refresh();
        return;
      }
      if (msg.type === "derived_measurement") {
        latest = mergeMeasurements(latest, [r]);
        if (onHistory) trends = mergeTrends(trends, [r]);
      } else waves = mergeChunks(waves, [r]);
      emit();
    },
    (status) => {
      onStatus(status);
      if (status === "open") {
        fullHistory = true;
        void refresh();
      }
    },
    device,
  );
  // Recovery also covers dropped frames and devices appearing after the initial load.
  const timer = setInterval(() => void refresh(), 5000);
  return () => {
    disposed = true;
    generation++;
    clearInterval(timer);
    stop();
  };
}

export interface TracePoint {
  x: number;
  y: number;
  move: boolean;
}
// Downsample only for rendering. Keep gap and segment transitions explicit.
export function trace(
  chunks: DerivedRecord[],
  channel: "ecg" | "ir" | "red",
  maxPoints = 800,
): TracePoint[] {
  const kind = channel === "ecg" ? "ecg" : "ppg";
  const samples: RawSample[] = chunks
    .flatMap((r) => r.samples ?? [])
    .filter((s) => s.type === kind)
    .sort((a, b) => (BigInt(a.t_us) < BigInt(b.t_us) ? -1 : 1));
  if (!samples.length) return [];
  const origin = BigInt(samples[0].t_us),
    end = BigInt(samples[samples.length - 1].t_us);
  const span = Number(end - origin) || 1;
  const values = samples.map((s) =>
    channel === "ecg" ? (s.adc ?? 0) : (s[channel] ?? 0),
  );
  const min = Math.min(...values),
    range = Math.max(...values) - min || 1;
  const step = Math.max(1, Math.ceil(samples.length / maxPoints));
  const out: TracePoint[] = [];
  let gap = true;
  samples.forEach((s, i) => {
    const previous = samples[i - 1];
    gap ||=
      !previous ||
      previous.segment !== s.segment ||
      BigInt(s.t_us) - BigInt(previous.t_us) >
        BigInt(kind === "ecg" ? 6000 : 30000) ||
      !!s.leads_off ||
      !!previous.leads_off;
    if (i % step === 0 || gap || i === samples.length - 1) {
      out.push({
        x: Number(BigInt(s.t_us) - origin) / span,
        y: 1 - (values[i] - min) / range,
        move: gap,
      });
      gap = false;
    }
  });
  return out;
}
