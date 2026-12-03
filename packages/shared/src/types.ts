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
  | { type: "alert"; data: MedicalAlert }
  | { type: "derived_measurement"; data: DerivedRecord }
  | { type: "waveform_chunk"; data: DerivedRecord };

export interface RawSample {
  type: "ecg" | "ppg" | "temperature";
  t_us: string;
  segment: string;
  adc?: number;
  raw?: number;
  red?: number;
  ir?: number;
  leads_off?: number;
}
export interface DerivedRecord {
  id: number;
  device_id: string;
  session_id: string;
  sequence: string;
  batch_id: number;
  start_batch_id: number;
  processor_version: string;
  metric: string;
  value: number | null;
  unit: string;
  start_us: string;
  end_us: string;
  state: "warming_up" | "usable" | "unavailable";
  reasons: string[];
  segment: string;
  landmark?: string;
  latency_us: string;
  instantaneous_rate?: number;
  samples?: RawSample[];
  observed_at: string | null;
  experimental: boolean;
}
export interface DerivedDevice {
  device_id: string;
  session_id: string;
  processor_version: string;
  latest: DerivedRecord[];
  last_raw_received_at?: string | null;
  acquisition_end_us?: string | null;
}
export interface DerivedQuery {
  session_id?: string;
  processor_version?: string;
  start_us?: string;
  end_us?: string;
  after_id?: number;
  limit?: number;
}
export interface ProcessingHealth {
  enabled: boolean;
  processor_version: string;
  cursor: number;
  backlog: number;
  failures: number;
  last_error?: string;
  last_successful_commit: string | null;
}
