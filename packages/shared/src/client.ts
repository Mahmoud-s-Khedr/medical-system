import type { DeviceSummary, MedicalAlert, VitalsPacket, WsMessage } from "./types";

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

  async getHealth(): Promise<{ status: string; mqtt_connected: boolean }> {
    return this.request("/api/v1/health");
  }

  async listDevices(): Promise<DeviceSummary[]> {
    return this.request("/api/v1/devices");
  }

  async getVitalsHistory(deviceId: string, limit = 100): Promise<VitalsPacket[]> {
    const params = new URLSearchParams({ limit: String(limit) });
    return this.request(`/api/v1/devices/${encodeURIComponent(deviceId)}/vitals?${params}`);
  }

  async listAlerts(limit = 50): Promise<MedicalAlert[]> {
    const params = new URLSearchParams({ limit: String(limit) });
    return this.request(`/api/v1/alerts?${params}`);
  }

  async acknowledgeAlert(alertId: number): Promise<void> {
    await this.request(`/api/v1/alerts/${alertId}/ack`, { method: "POST" });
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
