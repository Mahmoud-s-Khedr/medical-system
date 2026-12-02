import { useEffect, useMemo, useState } from "react";
import {
  MedicalApiClient,
  metrics,
  currentValue,
  watchDerived,
  trace,
  type DerivedDevice,
  type DerivedRecord,
} from "@medical/shared";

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
  const [latest, setLatest] = useState<DerivedRecord[]>([]),
    [waves, setWaves] = useState<DerivedRecord[]>([]);
  const [session, setSession] = useState(""),
    [status, setStatus] = useState("connecting"),
    [now, setNow] = useState(Date.now());
  useEffect(() => {
    let disposed = false;
    const load = () =>
      client
        .listDerivedDevices()
        .then((d) => {
          if (disposed) return;
          setDevices(d);
          setSelected((prev) => prev || d[0]?.device_id || "");
        })
        .catch((e) => setStatus(String(e)));
    void load();
    const timer = setInterval(load, 5000);
    return () => {
      disposed = true;
      clearInterval(timer);
    };
  }, [client]);
  useEffect(() => {
    setLatest([]);
    setWaves([]);
    setSession("");
    if (!selected) return;
    return watchDerived(
      client,
      selected,
      (l, w, s) => {
        setLatest(l);
        setWaves(w);
        setSession(s);
      },
      setStatus,
    );
  }, [client, selected]);
  useEffect(() => {
    const timer = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(timer);
  }, []);
  return (
    <main className="mx-auto max-w-6xl p-6 text-slate-200">
      <header className="mb-6 flex flex-wrap items-center justify-between gap-3">
        <div>
          <h1 className="text-xl font-bold">Raw-derived monitoring</h1>
          <p className="text-sm text-slate-400">
            Experimental engineering measurements · {status}
          </p>
        </div>
        <label>
          Device{" "}
          <select
            className="rounded border border-slate-700 bg-slate-900 p-2"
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
      {!devices.length && (
        <p>No processed raw devices yet. Waiting for acquisition data.</p>
      )}
      <p className="mb-4 text-xs text-slate-400">
        Session: {session || "--"} · History uses acquisition time; wall-clock
        age is unknown when no source clock anchor exists.
      </p>
      <section className="mb-6 grid gap-4 sm:grid-cols-3">
        {metrics.map(([metric, label]) => {
          const record = latest.find((r) => r.metric === metric),
            display = currentValue(record, now);
          return (
            <article
              className="rounded-xl border border-slate-800 bg-slate-900 p-4"
              key={metric}
            >
              <h2>{label}</h2>
              <p className="my-3 text-3xl">
                {display.value}{" "}
                <small className="text-sm">
                  {record?.unit ||
                    (metric === "contact_temperature" ? "°C" : "bpm")}
                </small>
              </p>
              <p className="text-xs text-slate-400">{display.status}</p>
            </article>
          );
        })}
      </section>
      {(["ecg", "ir", "red"] as const).map((channel) => {
        const points = trace(waves, channel),
          path = points
            .map(
              (p) =>
                `${p.move ? "M" : "L"}${(p.x * 1000).toFixed(2)},${(10 + p.y * 130).toFixed(2)}`,
            )
            .join(" ");
        return (
          <section
            key={channel}
            className="mb-4 rounded-xl border border-slate-800 bg-slate-900 p-4"
          >
            <h2>
              {channel === "ecg"
                ? "ECG · ADC counts"
                : `PPG ${channel.toUpperCase()} · raw counts`}
            </h2>
            <svg
              role="img"
              aria-label={`${channel} waveform over latest 10 acquisition seconds, with gaps`}
              viewBox="0 0 1000 150"
              className="w-full"
            >
              <path
                d={path}
                stroke={channel === "ecg" ? "#34d399" : "#38bdf8"}
                strokeWidth="1.5"
                fill="none"
              />
            </svg>
            <p className="text-xs text-slate-500">
              {points.length
                ? "Latest 10 acquisition seconds · gaps break the trace"
                : "Waiting for waveform"}
            </p>
          </section>
        );
      })}
    </main>
  );
}
