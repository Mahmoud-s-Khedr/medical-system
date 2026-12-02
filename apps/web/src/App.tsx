import { DerivedMonitor } from "./components/DerivedMonitor";
import { useEffect, useMemo, useState } from "react";
import {
  MedicalApiClient,
  type DeviceSummary,
  type MedicalAlert,
  type VitalsPacket,
} from "@medical/shared";
import { EcgChart } from "./components/EcgChart";
import { VitalsCard } from "./components/VitalsCard";

const API_URL =
  import.meta.env.VITE_API_URL?.toString() || "http://localhost:8080";
const ECG_BUFFER_LEN = 350;

function SuppliedApp() {
  const client = useMemo(() => new MedicalApiClient(API_URL), []);

  const [wsStatus, setWsStatus] = useState<"connecting" | "open" | "closed">(
    "connecting",
  );
  const [devices, setDevices] = useState<DeviceSummary[]>([]);
  const [selectedDevice, setSelectedDevice] = useState<string>("");
  const [latest, setLatest] = useState<VitalsPacket | null>(null);
  const [ecgBuffer, setEcgBuffer] = useState<number[]>(() =>
    new Array(ECG_BUFFER_LEN).fill(2048),
  );
  const [alerts, setAlerts] = useState<MedicalAlert[]>([]);

  useEffect(() => {
    let disposed = false;
    const load = () =>
      client
        .listDevices()
        .then((list) => {
          if (disposed) return;
          setDevices(list);
          setSelectedDevice((prev) => prev || list[0]?.device_id || "");
        })
        .catch(() => {});
    void load();
    const timer = setInterval(load, 5000);
    return () => {
      disposed = true;
      clearInterval(timer);
    };
  }, [client]);
  useEffect(() => {
    let disposed = false;
    setLatest(null);
    setEcgBuffer([]);
    setAlerts([]);
    const recover = () => {
      if (selectedDevice)
        void client
          .getVitalsHistory(selectedDevice, 1)
          .then((rows) => {
            if (!disposed) setLatest(rows[0] ?? null);
          })
          .catch(() => {});
      void client
        .listAlerts(30, selectedDevice)
        .then((rows) => {
          if (!disposed)
            setAlerts(rows.filter((a) => a.device_id === selectedDevice));
        })
        .catch(() => {});
    };
    recover();
    const stop = client.connectStream(
      (msg) => {
        if (msg.type === "vitals" && msg.data.device_id === selectedDevice) {
          const pkt = msg.data;
          setLatest(pkt);
          const incoming = pkt.ad8232.ecg_samples?.length
            ? pkt.ad8232.ecg_samples
            : [pkt.ad8232.ecg_raw];
          setEcgBuffer((buf) => [...buf, ...incoming].slice(-ECG_BUFFER_LEN));
        } else if (
          msg.type === "alert" &&
          msg.data.device_id === selectedDevice
        )
          setAlerts((prev) => [msg.data, ...prev].slice(0, 50));
      },
      (status) => {
        setWsStatus(status);
        if (status === "open") recover();
      },
      selectedDevice,
    );
    return () => {
      disposed = true;
      stop();
    };
  }, [client, selectedDevice]);

  const handleAck = async (id: number) => {
    try {
      await client.acknowledgeAlert(id);
      setAlerts((prev) =>
        prev.map((a) => (a.id === id ? { ...a, acknowledged: true } : a)),
      );
    } catch {
      // ignore
    }
  };

  return (
    <div className="mx-auto max-w-6xl px-4 py-6">
      <header className="mb-6 flex flex-wrap items-center justify-between gap-4 border-b border-slate-800 pb-4">
        <div>
          <h1 className="text-xl font-bold tracking-tight text-white">
            Medical Telemetry Monitor
          </h1>
          <p className="text-xs text-slate-400">
            ESP32-S3 → Mosquitto MQTT → Go + SQLite → Live WebSocket
          </p>
        </div>

        <div className="flex items-center gap-3">
          {devices.length > 0 && (
            <select
              value={selectedDevice}
              onChange={(e) => {
                const id = e.target.value;
                setSelectedDevice(id);
                const found = devices.find((d) => d.device_id === id);
                setLatest(found?.latest ?? null);
                setEcgBuffer(new Array(ECG_BUFFER_LEN).fill(2048));
              }}
              className="rounded-lg border border-slate-700 bg-slate-900 px-3 py-1.5 text-xs text-slate-200"
            >
              {devices.map((d) => (
                <option key={d.device_id} value={d.device_id}>
                  {d.device_id} ({d.simulated ? "SIM" : "HW"})
                </option>
              ))}
            </select>
          )}

          <span
            className={`inline-flex items-center gap-1.5 rounded-full px-3 py-1 text-xs font-medium ${
              wsStatus === "open"
                ? "bg-emerald-950 text-emerald-300 ring-1 ring-emerald-700"
                : "bg-amber-950 text-amber-300 ring-1 ring-amber-700"
            }`}
          >
            <span
              className={`h-2 w-2 rounded-full ${
                wsStatus === "open" ? "bg-emerald-400" : "bg-amber-400"
              }`}
            />
            {wsStatus === "open" ? "Live Stream" : "Reconnecting..."}
          </span>
        </div>
      </header>

      <section className="mb-6 grid grid-cols-1 gap-4 sm:grid-cols-2 lg:grid-cols-4">
        <VitalsCard
          label="Body Temperature"
          sensor="MAX30205"
          value={
            latest?.max30205.valid ? latest.max30205.temp_c.toFixed(2) : "--"
          }
          unit="°C"
          status={
            latest?.max30205.valid && latest.max30205.temp_c >= 38
              ? "warn"
              : "ok"
          }
          subtitle={
            latest
              ? latest.max30205.valid
                ? "Sensor OK"
                : "Read error"
              : "Waiting for data"
          }
        />

        <VitalsCard
          label="Heart Rate"
          sensor="MAX30101"
          value={
            latest?.max30101.finger_detected
              ? latest.max30101.hr_bpm.toFixed(0)
              : "--"
          }
          unit="BPM"
          status={latest?.max30101.finger_detected ? "ok" : "muted"}
          subtitle={
            latest
              ? latest.max30101.finger_detected
                ? "Finger detected"
                : "No finger on sensor"
              : "Waiting for data"
          }
        />

        <VitalsCard
          label="Blood Oxygen (SpO2)"
          sensor="MAX30101"
          value={
            latest?.max30101.finger_detected
              ? latest.max30101.spo2_pct.toFixed(1)
              : "--"
          }
          unit="%"
          status={
            latest?.max30101.finger_detected && latest.max30101.spo2_pct < 92
              ? "warn"
              : "ok"
          }
          subtitle={
            latest?.max30101.finger_detected
              ? `IR: ${latest.max30101.ir_raw}`
              : "Waiting for finger"
          }
        />

        <VitalsCard
          label="Device Status"
          sensor="ESP32-S3"
          value={latest ? (latest.simulated ? "SIM" : "HW") : "--"}
          subtitle={
            latest
              ? `v${latest.firmware} • seq #${latest.seq}`
              : "No telemetry yet"
          }
        />
      </section>

      <section className="mb-6">
        <EcgChart
          samples={ecgBuffer}
          leadsOff={latest?.ad8232.leads_off ?? false}
          sampleRateHz={latest?.ad8232.sample_rate_hz ?? 100}
        />
      </section>

      <section className="rounded-xl border border-slate-800 bg-slate-900/70 p-4">
        <h2 className="mb-3 text-sm font-semibold text-slate-200">
          Clinical Alerts
        </h2>
        {alerts.length === 0 ? (
          <p className="text-xs text-slate-500">No alerts recorded yet.</p>
        ) : (
          <ul className="divide-y divide-slate-800">
            {alerts.map((a) => (
              <li
                key={a.id}
                className="flex items-center justify-between gap-3 py-2.5 text-sm"
              >
                <div className="flex items-center gap-2.5">
                  <span
                    className={`rounded px-2 py-0.5 text-[11px] font-semibold uppercase ${
                      a.severity === "critical"
                        ? "bg-red-950 text-red-300"
                        : a.severity === "warning"
                          ? "bg-amber-950 text-amber-300"
                          : "bg-sky-950 text-sky-300"
                    }`}
                  >
                    {a.severity}
                  </span>
                  <div>
                    <p className="text-slate-200">{a.message}</p>
                    <p className="text-xs text-slate-500">
                      {a.device_id} •{" "}
                      {new Date(a.created_at).toLocaleTimeString()}
                    </p>
                  </div>
                </div>
                {a.acknowledged ? (
                  <span className="text-xs text-slate-500">Acknowledged</span>
                ) : (
                  <button
                    onClick={() => handleAck(a.id)}
                    className="rounded-md border border-slate-700 px-2.5 py-1 text-xs text-slate-200 hover:bg-slate-800"
                  >
                    Acknowledge
                  </button>
                )}
              </li>
            ))}
          </ul>
        )}
      </section>
    </div>
  );
}

export default function App() {
  const [mode, setMode] = useState("raw");
  return (
    <>
      <nav
        className="mx-auto flex max-w-6xl gap-3 px-6 pt-5"
        aria-label="Monitoring mode"
      >
        <button
          className="rounded border border-slate-700 px-3 py-2 text-slate-200"
          aria-pressed={mode === "raw"}
          onClick={() => setMode("raw")}
        >
          Raw-derived monitoring
        </button>
        <button
          className="rounded border border-slate-700 px-3 py-2 text-slate-200"
          aria-pressed={mode === "supplied"}
          onClick={() => setMode("supplied")}
        >
          Supplied vitals
        </button>
      </nav>
      {mode === "raw" ? <DerivedMonitor /> : <SuppliedApp />}
    </>
  );
}
