import type {
  DerivedDevice,
  DerivedRecord,
  DerivedQuery,
  ProcessingHealth,
  DeviceSummary,
  MedicalAlert,
  VitalsPacket,
  WsMessage,
} from "./types";

export class MedicalApiClient {
  private readonly baseUrl: string;

  constructor(baseUrl: string) {
    this.baseUrl = baseUrl.replace(/\/+$/, "");
  }

  private async request<T>(path: string, init?: RequestInit): Promise<T> {
    const res = await fetch(`${this.baseUrl}${path}`, {
      headers: { "Content-Type": "application/json", ...(init?.headers ?? {}) },
      ...init,
    });
    if (!res.ok) {
      const text = await res.text().catch(() => "");
      throw new Error(`HTTP ${res.status} on ${path}: ${text}`);
    }
    return res.json() as Promise<T>;
  }

  async getHealth(): Promise<{
    status: string;
    mqtt_connected: boolean;
    processing: ProcessingHealth;
  }> {
    return this.request("/api/v1/health");
  }

  async listDevices(): Promise<DeviceSummary[]> {
    return this.request("/api/v1/devices");
  }

  async getVitalsHistory(
    deviceId: string,
    limit = 100,
  ): Promise<VitalsPacket[]> {
    const params = new URLSearchParams({ limit: String(limit) });
    return this.request(
      `/api/v1/devices/${encodeURIComponent(deviceId)}/vitals?${params}`,
    );
  }

  async listAlerts(limit = 50, deviceId?: string): Promise<MedicalAlert[]> {
    const params = new URLSearchParams({ limit: String(limit) });
    if (deviceId) params.set("device_id", deviceId);
    return this.request(`/api/v1/alerts?${params}`);
  }

  async acknowledgeAlert(alertId: number): Promise<void> {
    await this.request(`/api/v1/alerts/${alertId}/ack`, { method: "POST" });
  }

  listDerivedDevices(): Promise<DerivedDevice[]> {
    return this.request("/api/v1/derived/devices");
  }

  getDerivedHistory(
    deviceId: string,
    kind: "measurements" | "events",
    query: DerivedQuery = {},
  ): Promise<DerivedRecord[]> {
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(query))
      if (value !== undefined) params.set(key, String(value));
    return this.request(
      `/api/v1/derived/devices/${encodeURIComponent(deviceId)}/${kind}?${params}`,
    );
  }

  getTrends(
    deviceId: string,
    query: {
      session_id?: string;
      processor_version?: string;
      end_us?: string;
      duration_us?: string;
    } = {},
  ): Promise<DerivedRecord[]> {
    const params = new URLSearchParams(
      Object.entries(query).filter(([, v]) => v !== undefined) as [
        string,
        string,
      ][],
    );
    return this.request(
      `/api/v1/derived/devices/${encodeURIComponent(deviceId)}/trends?${params}`,
    );
  }

  getWaveforms(
    deviceId: string,
    query: {
      session_id?: string;
      processor_version?: string;
      end_us?: string;
      duration_us?: string;
    } = {},
  ): Promise<DerivedRecord[]> {
    const params = new URLSearchParams();
    for (const [key, value] of Object.entries(query))
      if (value !== undefined) params.set(key, value);
    return this.request(
      `/api/v1/derived/devices/${encodeURIComponent(deviceId)}/waveforms?${params}`,
    );
  }

  connectStream(
    onMessage: (msg: WsMessage) => void,
    onStatus?: (status: "connecting" | "open" | "closed") => void,
    deviceId?: string,
  ): () => void {
    let closed = false;
    let ws: WebSocket | null = null;
    let retryTimer: ReturnType<typeof setTimeout> | null = null;

    const wsBase = this.baseUrl.replace(/^http/i, "ws");
    const query = deviceId ? `?device_id=${encodeURIComponent(deviceId)}` : "";
    const url = `${wsBase}/ws${query}`;

    const connect = () => {
      if (closed) return;
      onStatus?.("connecting");
      ws = new WebSocket(url);

      ws.onopen = () => {
        onStatus?.("open");
      };

      ws.onmessage = (event) => {
        try {
          const parsed = JSON.parse(String(event.data)) as WsMessage;
          onMessage(parsed);
        } catch {
          // Ignore malformed frames
        }
      };

      ws.onclose = () => {
        onStatus?.("closed");
        if (!closed) {
          retryTimer = setTimeout(connect, 2000);
        }
      };

      ws.onerror = () => {
        ws?.close();
      };
    };

    connect();

    return () => {
      closed = true;
      if (retryTimer) clearTimeout(retryTimer);
      ws?.close();
    };
  }
}
