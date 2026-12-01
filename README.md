# Wearable Health Monitoring System

A wearable sensor acquisition system with server-side physiological processing
and web visualization.

## Architecture

```text
ESP32-S3 + sensors
        │ raw, timestamped sensor data over MQTT / Wi-Fi
        ▼
Go backend
        │ storage, signal processing, and physiological metrics
        ▼
React + Vite web application
        └── Optional React Native mobile application
```

The ESP32-S3 connects to three sensors:

- **AD8232:** ECG acquisition.
- **MAX30101:** red and infrared PPG acquisition.
- **MAX30205:** temperature acquisition.

Firmware is written in C/C++ and handles only acquisition, timestamps,
buffering, and transmission. Physiological analysis and medical calculations
belong in the Go backend.

Planned backend metrics include heart rate, heart rate variability (HRV), and
blood oxygen saturation (SpO₂). Respiratory rate may be explored later.
Blood pressure estimation is experimental and requires calibration and
validation against reference instruments.

The presentation layer will support real-time monitoring, historical
measurements, and data visualization. Acquisition, communication, processing,
and presentation are separate components so each can evolve independently.

## Planned repository layout

```text
firmware/          ESP32-S3 firmware and sensor integration
services/backend/ Go ingestion, storage, and processing
apps/web/         React + Vite dashboard
apps/mobile/      Optional React Native client
packages/shared/  Shared client contracts
infra/            Local infrastructure configuration
```

## Status

Native ESP-IDF is the sole firmware implementation. Stage 1 acquires raw ECG,
paired red/IR PPG, and temperature, and emits serial NDJSON. See [firmware setup](firmware/native/README.md),
the [approved plan](FIRMWARE_PLAN.md), and [validation status](firmware/native/VALIDATION.md).
Optional Wi-Fi connection uses locally hardcoded test credentials; see the
[development Wi-Fi setup](firmware/native/README.md#development-wi-fi).
MQTT transmission and physiological processing are deferred.
