export interface Max30205Reading {
  temp_c: number;
  valid: boolean;
}

export interface Max30101Reading {
  hr_bpm: number;
  spo2_pct: number;
  ir_raw: number;
  red_raw: number;
  finger_detected: boolean;
}

export interface Ad8232Reading {
  ecg_raw: number;
  ecg_samples?: number[];
  sample_rate_hz?: number;
  leads_off: boolean;
}

export interface VitalsPacket {
  id?: number;
  device_id: string;
  firmware: string;
  simulated: boolean;
  seq: number;
  timestamp_ms: number;
  received_at: string;
  max30205: Max30205Reading;
  max30101: Max30101Reading;
  ad8232: Ad8232Reading;
}

export interface DeviceSummary {
  device_id: string;
  firmware: string;
  simulated: boolean;
  last_seen: string;
  latest?: VitalsPacket;
}

export type AlertSeverity = "info" | "warning" | "critical";

export interface MedicalAlert {
  id: number;
  device_id: string;
  severity: AlertSeverity;
  code: string;
  message: string;
  created_at: string;
  acknowledged: boolean;
}

export type WsMessage =
  | { type: "vitals"; data: VitalsPacket }
  | { type: "alert"; data: MedicalAlert };
