import { DerivedMonitor } from "./src/DerivedMonitor";
import { StatusBar } from "expo-status-bar";
import { useEffect, useMemo, useState } from "react";
import {
  Platform,
  Pressable,
  SafeAreaView,
  ScrollView,
  StyleSheet,
  Text,
  TextInput,
  View,
} from "react-native";
import {
  MedicalApiClient,
  type MedicalAlert,
  type DeviceSummary,
  type VitalsPacket,
} from "@medical/shared";

const DEFAULT_API_URL =
  process.env.EXPO_PUBLIC_API_URL ||
  (Platform.OS === "android"
    ? "http://10.0.2.2:8080"
    : "http://localhost:8080");

const ECG_POINTS = 80;

function SuppliedApp() {
  const [apiUrl, setApiUrl] = useState(DEFAULT_API_URL);
  const [activeUrl, setActiveUrl] = useState(DEFAULT_API_URL);
  const [wsStatus, setWsStatus] = useState<"connecting" | "open" | "closed">(
    "connecting",
  );
  const [latest, setLatest] = useState<VitalsPacket | null>(null);
  const [ecg, setEcg] = useState<number[]>(() =>
    new Array(ECG_POINTS).fill(2048),
  );
  const [alerts, setAlerts] = useState<MedicalAlert[]>([]);
  const [devices, setDevices] = useState<DeviceSummary[]>([]);
  const [selected, setSelected] = useState("");

  const client = useMemo(() => new MedicalApiClient(activeUrl), [activeUrl]);

  useEffect(() => {
    let disposed = false;
    const load = () =>
      client
        .listDevices()
        .then((list) => {
          if (disposed) return;
          setDevices(list);
          setSelected((prev) => prev || list[0]?.device_id || "");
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
    setEcg(new Array(ECG_POINTS).fill(2048));
    setAlerts([]);
    const load = () => {
      if (selected)
        void client
          .getVitalsHistory(selected, 1)
          .then((rows) => {
            if (!disposed) setLatest(rows[0] ?? null);
          })
          .catch(() => {});
      void client
        .listAlerts(20, selected)
        .then((rows) => {
          if (!disposed)
            setAlerts(rows.filter((a) => a.device_id === selected));
        })
        .catch(() => {});
    };
    load();
    const stop = client.connectStream(
      (msg) => {
        if (msg.type === "vitals" && msg.data.device_id === selected) {
          const pkt = msg.data;
          setLatest(pkt);
          const samples = pkt.ad8232.ecg_samples?.length
            ? pkt.ad8232.ecg_samples
            : [pkt.ad8232.ecg_raw];
          setEcg((prev) => [...prev, ...samples].slice(-ECG_POINTS));
        } else if (msg.type === "alert" && msg.data.device_id === selected)
          setAlerts((prev) => [msg.data, ...prev].slice(0, 30));
      },
      (status) => {
        setWsStatus(status);
        if (status === "open") load();
      },
      selected,
    );
    return () => {
      disposed = true;
      stop();
    };
  }, [client, selected]);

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
    <SafeAreaView style={styles.container}>
      <StatusBar style="light" />
      <ScrollView contentContainerStyle={styles.content}>
        <View style={styles.header}>
          <View>
            <Text style={styles.title}>Medical Monitor</Text>
            <Text style={styles.subtitle}>
              {latest
                ? `${latest.device_id} (${latest.simulated ? "SIM" : "HW"})`
                : "Waiting for device..."}
            </Text>
          </View>
          <View
            style={[
              styles.badge,
              wsStatus === "open" ? styles.badgeLive : styles.badgeWarn,
            ]}
          >
            <Text style={styles.badgeText}>
              {wsStatus === "open" ? "LIVE" : "OFFLINE"}
            </Text>
          </View>
        </View>

        <View style={styles.urlRow}>
          <TextInput
            value={apiUrl}
            onChangeText={setApiUrl}
            placeholder="http://192.168.1.x:8080"
            placeholderTextColor="#64748b"
            autoCapitalize="none"
            autoCorrect={false}
            style={styles.input}
          />
          <Pressable
            onPress={() => setActiveUrl(apiUrl.trim())}
            style={styles.connectBtn}
          >
            <Text style={styles.connectBtnText}>Connect</Text>
          </Pressable>
        </View>

        <View style={{ flexDirection: "row", gap: 8, flexWrap: "wrap" }}>
          {devices.map((d) => (
            <Pressable
              key={d.device_id}
              onPress={() => setSelected(d.device_id)}
            >
              <Text
                style={{
                  color: selected === d.device_id ? "#38bdf8" : "#94a3b8",
                  padding: 8,
                }}
              >
                {d.device_id}
              </Text>
            </Pressable>
          ))}
        </View>
        <View style={styles.grid}>
          <View style={styles.card}>
            <Text style={styles.cardLabel}>Body Temp</Text>
            <Text style={styles.cardValue}>
              {latest?.max30205.valid
                ? `${latest.max30205.temp_c.toFixed(2)} °C`
                : "--"}
            </Text>
          </View>

          <View style={styles.card}>
            <Text style={styles.cardLabel}>Heart Rate</Text>
            <Text style={styles.cardValue}>
              {latest?.max30101.finger_detected
                ? `${latest.max30101.hr_bpm.toFixed(0)} BPM`
                : "--"}
            </Text>
          </View>

          <View style={styles.card}>
            <Text style={styles.cardLabel}>SpO2</Text>
            <Text style={styles.cardValue}>
              {latest?.max30101.finger_detected
                ? `${latest.max30101.spo2_pct.toFixed(1)} %`
                : "--"}
            </Text>
          </View>

          <View style={styles.card}>
            <Text style={styles.cardLabel}>ECG Leads</Text>
            <Text
              style={[
                styles.cardValue,
                latest?.ad8232.leads_off ? styles.textDanger : styles.textOk,
              ]}
            >
              {latest ? (latest.ad8232.leads_off ? "OFF" : "OK") : "--"}
            </Text>
          </View>
        </View>

        <View style={styles.panel}>
          <Text style={styles.panelTitle}>Live ECG Trace (AD8232)</Text>
          <View style={styles.ecgBox}>
            {ecg.map((sample, idx) => {
              const norm = Math.max(0, Math.min(1, sample / 4095));
              return (
                <View
                  key={idx}
                  style={{
                    flex: 1,
                    height: 90,
                    justifyContent: "flex-end",
                  }}
                >
                  <View
                    style={{
                      height: 3,
                      marginBottom: norm * 82,
                      backgroundColor: latest?.ad8232.leads_off
                        ? "#ef4444"
                        : "#22c55e",
                    }}
                  />
                </View>
              );
            })}
          </View>
        </View>

        <View style={styles.panel}>
          <Text style={styles.panelTitle}>Clinical Alerts</Text>
          {alerts.length === 0 ? (
            <Text style={styles.muted}>No alerts yet.</Text>
          ) : (
            alerts.map((a) => (
              <View key={a.id} style={styles.alertRow}>
                <View style={{ flex: 1 }}>
                  <Text style={styles.alertMsg}>{a.message}</Text>
                  <Text style={styles.muted}>
                    {a.severity.toUpperCase()} • {a.device_id}
                  </Text>
                </View>
                {!a.acknowledged ? (
                  <Pressable
                    onPress={() => handleAck(a.id)}
                    style={styles.ackBtn}
                  >
                    <Text style={styles.ackText}>Ack</Text>
                  </Pressable>
                ) : (
                  <Text style={styles.muted}>Ack</Text>
                )}
              </View>
            ))
          )}
        </View>
      </ScrollView>
    </SafeAreaView>
  );
}

const styles = StyleSheet.create({
  container: { flex: 1, backgroundColor: "#020617" },
  content: { padding: 16, gap: 16 },
  header: {
    flexDirection: "row",
    justifyContent: "space-between",
    alignItems: "center",
  },
  title: { color: "#f8fafc", fontSize: 22, fontWeight: "700" },
  subtitle: { color: "#94a3b8", fontSize: 12, marginTop: 2 },
  badge: { paddingHorizontal: 10, paddingVertical: 4, borderRadius: 999 },
  badgeLive: { backgroundColor: "#064e3b" },
  badgeWarn: { backgroundColor: "#78350f" },
  badgeText: { color: "#e2e8f0", fontSize: 11, fontWeight: "700" },
  urlRow: { flexDirection: "row", gap: 8 },
  input: {
    flex: 1,
    backgroundColor: "#0f172a",
    color: "#e2e8f0",
    borderWidth: 1,
    borderColor: "#1e293b",
    borderRadius: 8,
    paddingHorizontal: 10,
    paddingVertical: 8,
    fontSize: 12,
  },
  connectBtn: {
    backgroundColor: "#0284c7",
    borderRadius: 8,
    paddingHorizontal: 14,
    justifyContent: "center",
  },
  connectBtnText: { color: "#fff", fontSize: 12, fontWeight: "600" },
  grid: { flexDirection: "row", flexWrap: "wrap", gap: 10 },
  card: {
    width: "48%",
    backgroundColor: "#0f172a",
    borderWidth: 1,
    borderColor: "#1e293b",
    borderRadius: 12,
    padding: 14,
  },
  cardLabel: { color: "#94a3b8", fontSize: 12 },
  cardValue: {
    color: "#f8fafc",
    fontSize: 22,
    fontWeight: "700",
    marginTop: 6,
  },
  textOk: { color: "#22c55e" },
  textDanger: { color: "#ef4444" },
  panel: {
    backgroundColor: "#0f172a",
    borderWidth: 1,
    borderColor: "#1e293b",
    borderRadius: 12,
    padding: 14,
    gap: 10,
  },
  panelTitle: { color: "#e2e8f0", fontSize: 14, fontWeight: "600" },
  ecgBox: {
    flexDirection: "row",
    backgroundColor: "#020617",
    borderRadius: 8,
    padding: 6,
    height: 102,
  },
  alertRow: {
    flexDirection: "row",
    alignItems: "center",
    gap: 10,
    borderTopWidth: 1,
    borderTopColor: "#1e293b",
    paddingTop: 8,
  },
  alertMsg: { color: "#e2e8f0", fontSize: 13 },
  muted: { color: "#64748b", fontSize: 11 },
  ackBtn: {
    borderWidth: 1,
    borderColor: "#334155",
    borderRadius: 6,
    paddingHorizontal: 10,
    paddingVertical: 4,
  },
  ackText: { color: "#e2e8f0", fontSize: 11 },
});

export default function App() {
  const [mode, setMode] = useState("raw");
  return (
    <SafeAreaView style={{ flex: 1, backgroundColor: "#020617" }}>
      <View style={{ flexDirection: "row", gap: 8, padding: 12 }}>
        <Pressable
          accessibilityRole="button"
          accessibilityState={{ selected: mode === "raw" }}
          onPress={() => setMode("raw")}
        >
          <Text style={{ color: "#38bdf8", padding: 8 }}>
            Raw-derived monitoring
          </Text>
        </Pressable>
        <Pressable
          accessibilityRole="button"
          accessibilityState={{ selected: mode === "supplied" }}
          onPress={() => setMode("supplied")}
        >
          <Text style={{ color: "#38bdf8", padding: 8 }}>Supplied vitals</Text>
        </Pressable>
      </View>
      {mode === "raw" ? (
        <DerivedMonitor defaultURL={DEFAULT_API_URL} />
      ) : (
        <SuppliedApp />
      )}
    </SafeAreaView>
  );
}
