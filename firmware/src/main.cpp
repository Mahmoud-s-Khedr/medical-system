#include <Arduino.h>
#include <freertos/FreeRTOS.h>
#include <freertos/task.h>
#include "config.h"
#include "sensor_types.h"
#include "sensors.h"
#include "network_manager.h"

// Core 1: deterministic 100 Hz sensor sampling (AD8232 ECG + I2C vitals)
static void sensorTask(void* /*pvParameters*/) {
    TickType_t lastWake = xTaskGetTickCount();
    uint32_t lastLogMs = 0;
    VitalsData batch = {};

    for (;;) {
        if (Sensors::tick(batch)) {
            TelemetryNet::enqueueTelemetry(batch);
            digitalWrite(PIN_STATUS_LED,
                         TelemetryNet::isConnected() && !batch.ecgLeadsOff);

            uint32_t now = millis();
            if (now - lastLogMs >= SERIAL_LOG_MS) {
                lastLogMs = now;
                Serial.printf("[%s #%lu] Temp: %.2f C (%s) | HR: %.1f BPM | SpO2: %.1f%% (Finger:%d) | ECG: %d (%u samples, LeadsOff:%d)\n",
                              TelemetryNet::deviceId(),
                              (unsigned long)batch.seq,
                              batch.bodyTempC,
                              batch.tempValid ? "OK" : "ERR",
                              batch.heartRateBpm,
                              batch.spo2Percent,
                              batch.fingerDetected ? 1 : 0,
                              batch.ecgRaw,
                              batch.ecgSampleCount,
                              batch.ecgLeadsOff ? 1 : 0);
            }
        }
        vTaskDelayUntil(&lastWake, pdMS_TO_TICKS(ECG_SAMPLE_PERIOD_MS));
    }
}

// Core 0: Wi-Fi, MQTT publishing, and optional local diagnostic HTTP server
static void networkTask(void* /*pvParameters*/) {
    TelemetryNet::init();
    for (;;) {
        TelemetryNet::loop();
        vTaskDelay(pdMS_TO_TICKS(5));
    }
}

void setup() {
    Serial.begin(115200);
    delay(500);

    Serial.println("\n========================================");
    Serial.printf(" ESP32-S3 Health Monitor v%s\n", FIRMWARE_VERSION);
    Serial.printf(" Mode: %s\n", SIM_MODE ? "SIMULATION (Wokwi)" : "REAL HARDWARE");
    Serial.printf(" PSRAM: %s (%u bytes free)\n",
                  psramFound() ? "FOUND" : "NOT FOUND",
                  ESP.getFreePsram());
    Serial.println("========================================");

    pinMode(PIN_STATUS_LED, OUTPUT);
    digitalWrite(PIN_STATUS_LED, LOW);

    Sensors::init();

    xTaskCreatePinnedToCore(networkTask, "net_task",    8192, nullptr, 1, nullptr, 0);
    xTaskCreatePinnedToCore(sensorTask,  "sensor_task", 4096, nullptr, 2, nullptr, 1);
}

void loop() {
    // Work is handled by FreeRTOS tasks pinned to Core 0 and Core 1.
    vTaskDelay(pdMS_TO_TICKS(1000));
}
