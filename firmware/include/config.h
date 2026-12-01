#pragma once

// ============================================================================
// Board: ESP32-S3-DevKitC-1-N8R2 (8MB Flash, 2MB Quad PSRAM)
// All GPIOs avoid strapping pins (0, 3, 45, 46), USB (19, 20), and Flash/PSRAM.
// ============================================================================

#define FIRMWARE_VERSION    "1.1.0"

// --- Shared I2C Bus (MAX30205 @ 0x48, MAX30101 @ 0x57) ---
#define PIN_I2C_SDA         8
#define PIN_I2C_SCL         9
#define I2C_FREQ_HZ         400000

#define ADDR_MAX30205       0x48
#define ADDR_MAX30101       0x57

// --- AD8232 Single-Lead ECG (ADC1 only — ADC2 conflicts with Wi-Fi) ---
#define PIN_AD8232_OUT      4   // ADC1_CH3
#define PIN_AD8232_LO_PLUS  5
#define PIN_AD8232_LO_MINUS 6

// --- Optional Status LED ---
#define PIN_STATUS_LED      2

// ============================================================================
// Optional local secrets override (gitignored: include/secrets.h)
// ============================================================================
#if !SIM_MODE
  #if __has_include("secrets.h")
    #include "secrets.h"
  #endif
#endif

// ============================================================================
// Wi-Fi Configuration
// ============================================================================
#if SIM_MODE
  #define WIFI_SSID         "Wokwi-GUEST"
  #define WIFI_PASSWORD     ""
  #define WIFI_CHANNEL      6
#else
  #ifndef WIFI_SSID
    #define WIFI_SSID       "YOUR_WIFI_SSID"
  #endif
  #ifndef WIFI_PASSWORD
    #define WIFI_PASSWORD   "YOUR_WIFI_PASSWORD"
  #endif
  #define WIFI_CHANNEL      0   // 0 = auto-scan
#endif

// ============================================================================
// Telemetry & Network Features
// ============================================================================
#define ENABLE_WEB_SERVER   1   // Local diagnostic page & /api/vitals
#define WEB_SERVER_PORT     80

#define ENABLE_MQTT         1   // Publishes batched vitals + ECG to health/<device_id>/vitals
#ifndef MQTT_BROKER
  #if SIM_MODE
    // Wokwi Private IoT Gateway routes host.wokwi.internal to your host machine
    #define MQTT_BROKER     "host.wokwi.internal"
  #else
    #define MQTT_BROKER     "192.168.1.100"
  #endif
#endif
#ifndef MQTT_PORT
  #define MQTT_PORT         1883
#endif

// --- Sampling & Batching ---
// 10 ms tick = 100 Hz ECG sampling; 25 samples per batch = 250 ms telemetry cadence (4 Hz)
#define ECG_SAMPLE_RATE_HZ  100
#define ECG_SAMPLE_PERIOD_MS (1000 / ECG_SAMPLE_RATE_HZ)
#define ECG_BATCH_SIZE      25
#define I2C_POLL_DIVIDER    5   // Poll MAX30205 / MAX30101 every 50 ms (20 Hz)
#define SERIAL_LOG_MS       2000
