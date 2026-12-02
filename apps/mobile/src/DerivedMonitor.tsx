import { useEffect, useMemo, useState } from "react";
import {
  ScrollView,
  View,
  Text,
  TextInput,
  Pressable,
  StyleSheet,
} from "react-native";
import {
  MedicalApiClient,
  metrics,
  currentValue,
  watchDerived,
  trace,
  type DerivedDevice,
  type DerivedRecord,
} from "@medical/shared";

export function DerivedMonitor({ defaultURL }: { defaultURL: string }) {
  const [url, setURL] = useState(defaultURL),
    [active, setActive] = useState(defaultURL);
  const client = useMemo(() => new MedicalApiClient(active), [active]);
  const [devices, setDevices] = useState<DerivedDevice[]>([]),
    [selected, setSelected] = useState("");
  const [latest, setLatest] = useState<DerivedRecord[]>([]),
    [waves, setWaves] = useState<DerivedRecord[]>([]);
  const [session, setSession] = useState(""),
    [status, setStatus] = useState("connecting"),
    [now, setNow] = useState(Date.now());
  useEffect(() => {
    let disposed = false;
    setDevices([]);
    setSelected("");
    const load = () =>
      client
        .listDerivedDevices()
        .then((d) => {
          if (disposed) return;
          setDevices(d);
          setSelected((prev) => prev || d[0]?.device_id || "");
        })
        .catch((e) => {
          if (!disposed) setStatus(String(e));
        });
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
    <ScrollView contentContainerStyle={styles.content}>
      <Text style={styles.title}>Raw-derived monitoring</Text>
      <Text style={styles.muted}>
        Experimental engineering measurements · {status}
      </Text>
      <TextInput
        accessibilityLabel="Backend URL"
        value={url}
        onChangeText={setURL}
        autoCapitalize="none"
        autoCorrect={false}
        style={styles.input}
      />
      <Pressable onPress={() => setActive(url.trim())}>
        <Text style={styles.link}>Connect</Text>
      </Pressable>
      <Text style={styles.text}>Device</Text>
      <View style={{ flexDirection: "row", flexWrap: "wrap", gap: 8 }}>
        {devices.map((d) => (
          <Pressable
            key={d.device_id}
            accessibilityRole="button"
            accessibilityState={{ selected: selected === d.device_id }}
            onPress={() => setSelected(d.device_id)}
            style={styles.card}
          >
            <Text
              style={{
                color: selected === d.device_id ? "#38bdf8" : "#cbd5e1",
              }}
            >
              {d.device_id}
            </Text>
          </Pressable>
        ))}
      </View>
      {!devices.length && (
        <Text style={styles.muted}>Waiting for processed raw devices.</Text>
      )}
      <Text style={styles.muted}>
        Session: {session || "--"}. History has unknown acquisition age without
        a source clock anchor.
      </Text>
      {metrics.map(([metric, label]) => {
        const r = latest.find((r) => r.metric === metric),
          display = currentValue(r, now);
        return (
          <View key={metric} style={styles.card}>
            <Text style={styles.text}>{label}</Text>
            <Text style={styles.title}>
              {display.value}{" "}
              {r?.unit || (metric === "contact_temperature" ? "°C" : "bpm")}
            </Text>
            <Text style={styles.muted}>{display.status}</Text>
          </View>
        );
      })}
      {(["ecg", "ir", "red"] as const).map((channel) => (
        <Wave key={channel} channel={channel} waves={waves} />
      ))}
    </ScrollView>
  );
}
function Wave({
  channel,
  waves,
}: {
  channel: "ecg" | "ir" | "red";
  waves: DerivedRecord[];
}) {
  const [width, setWidth] = useState(300),
    points = trace(waves, channel, 250);
  return (
    <View style={styles.card}>
      <Text style={styles.text}>
        {channel === "ecg"
          ? "ECG · ADC counts"
          : `PPG ${channel.toUpperCase()} · raw counts`}
      </Text>
      <View
        accessible
        accessibilityLabel={`${channel} waveform, latest ten acquisition seconds with gaps`}
        style={{ height: 120, overflow: "hidden", marginVertical: 8 }}
        onLayout={(e) => setWidth(e.nativeEvent.layout.width)}
      >
        {points.map((p, i) => {
          const prev = points[i - 1];
          if (!prev || p.move) return null;
          const dx = (p.x - prev.x) * width,
            dy = (p.y - prev.y) * 110,
            len = Math.sqrt(dx * dx + dy * dy);
          return (
            <View
              key={i}
              style={{
                position: "absolute",
                left: ((p.x + prev.x) * width) / 2 - len / 2,
                top: (p.y + prev.y) * 55 + 4,
                width: len,
                height: 1,
                backgroundColor: channel === "ecg" ? "#34d399" : "#38bdf8",
                transform: [{ rotate: `${Math.atan2(dy, dx)}rad` }],
              }}
            />
          );
        })}
      </View>
      <Text style={styles.muted}>
        {points.length
          ? "Latest 10 acquisition seconds · gaps break the trace"
          : "Waiting for waveform"}
      </Text>
    </View>
  );
}
const styles = StyleSheet.create({
  content: { padding: 16, gap: 12 },
  title: { fontSize: 22, color: "#f8fafc", fontWeight: "700" },
  text: { color: "#e2e8f0" },
  muted: { color: "#94a3b8", fontSize: 12 },
  link: { color: "#38bdf8", padding: 8 },
  input: {
    backgroundColor: "#0f172a",
    color: "#f8fafc",
    padding: 12,
    borderRadius: 8,
  },
  card: { backgroundColor: "#0f172a", padding: 14, borderRadius: 10, gap: 6 },
});
