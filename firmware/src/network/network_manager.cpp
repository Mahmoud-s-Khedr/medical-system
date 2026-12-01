#include <Arduino.h>
#include <WiFi.h>
#include <WebServer.h>
#include <PubSubClient.h>
#include <ArduinoJson.h>
#include <freertos/FreeRTOS.h>
#include <freertos/queue.h>
#include "config.h"
#include "network_manager.h"

namespace TelemetryNet {

static char gDeviceId[32] = "esp32s3-sim-01";
static char gMqttTopic[64] = "health/esp32s3-sim-01/vitals";

static QueueHandle_t telemetryQueue = nullptr;
static VitalsData latestVitals = {};

#if ENABLE_WEB_SERVER
static WebServer server(WEB_SERVER_PORT);
#endif

#if ENABLE_MQTT
static WiFiClient wifiClient;
static PubSubClient mqttClient(wifiClient);
static uint32_t lastMqttAttemptMs = 0;
#endif

static void initDeviceId() {
#ifdef DEVICE_ID_OVERRIDE
    snprintf(gDeviceId, sizeof(gDeviceId), "%s", DEVICE_ID_OVERRIDE);
#elif SIM_MODE
    snprintf(gDeviceId, sizeof(gDeviceId), "esp32s3-sim-01");
#else
    uint64_t mac = ESP.getEfuseMac();
    snprintf(gDeviceId, sizeof(gDeviceId), "esp32s3-%06llx",
             (unsigned long long)(mac & 0xFFFFFFULL));
#endif
    snprintf(gMqttTopic, sizeof(gMqttTopic), "health/%s/vitals", gDeviceId);
}

static String serializeVitalsJson(const VitalsData& v) {
    JsonDocument doc;
    doc["device_id"]      = gDeviceId;
    doc["firmware"]       = FIRMWARE_VERSION;
    doc["simulated"]      = v.simulated;
    doc["seq"]            = v.seq;
    doc["timestamp_ms"]   = v.timestampMs;

    JsonObject temp = doc["max30205"].to<JsonObject>();
    temp["temp_c"]        = roundf(v.bodyTempC * 100.0f) / 100.0f;
    temp["valid"]         = v.tempValid;

    JsonObject ox = doc["max30101"].to<JsonObject>();
    ox["hr_bpm"]          = roundf(v.heartRateBpm * 10.0f) / 10.0f;
    ox["spo2_pct"]        = roundf(v.spo2Percent * 10.0f) / 10.0f;
    ox["ir_raw"]          = v.irRaw;
    ox["red_raw"]         = v.redRaw;
    ox["finger_detected"] = v.fingerDetected;

    JsonObject ecg = doc["ad8232"].to<JsonObject>();
    ecg["ecg_raw"]        = v.ecgRaw;
    ecg["sample_rate_hz"] = ECG_SAMPLE_RATE_HZ;
    ecg["leads_off"]      = v.ecgLeadsOff;

    JsonArray samples = ecg["ecg_samples"].to<JsonArray>();
    for (uint8_t i = 0; i < v.ecgSampleCount; i++) {
        samples.add(v.ecgSamples[i]);
    }

    String out;
    serializeJson(doc, out);
    return out;
}

#if ENABLE_WEB_SERVER
static void setupWebServer() {
    server.on("/", HTTP_GET, []() {
        String html = "<!doctype html><html><body style='font-family:sans-serif;background:#0f172a;color:#e2e8f0;padding:24px'>"
                      "<h2>ESP32-S3 Diagnostic Node</h2>"
                      "<p>Device ID: <b>" + String(gDeviceId) + "</b></p>"
                      "<p>MQTT Topic: <code>" + String(gMqttTopic) + "</code></p>"
                      "<p>Raw JSON: <a style='color:#38bdf8' href='/api/vitals'>/api/vitals</a></p>"
                      "</body></html>";
        server.send(200, "text/html", html);
    });
    server.on("/api/vitals", HTTP_GET, []() {
        server.sendHeader("Access-Control-Allow-Origin", "*");
        server.send(200, "application/json", serializeVitalsJson(latestVitals));
    });
    server.begin();
    Serial.printf("[Web] Diagnostic server on port %d\n", WEB_SERVER_PORT);
}
#endif

void init() {
    initDeviceId();
    telemetryQueue = xQueueCreate(8, sizeof(VitalsData));

    WiFi.mode(WIFI_STA);
    WiFi.setAutoReconnect(true);
    Serial.printf("[WiFi] Device '%s' connecting to '%s'...\n", gDeviceId, WIFI_SSID);

    if (WIFI_CHANNEL > 0) {
        WiFi.begin(WIFI_SSID, WIFI_PASSWORD, WIFI_CHANNEL);
    } else {
        WiFi.begin(WIFI_SSID, WIFI_PASSWORD);
    }

    uint32_t startMs = millis();
    while (WiFi.status() != WL_CONNECTED && (millis() - startMs) < 15000) {
        vTaskDelay(pdMS_TO_TICKS(250));
        Serial.print(".");
    }
    Serial.println();

    if (WiFi.status() == WL_CONNECTED) {
        Serial.printf("[WiFi] Connected! IP: %s\n", WiFi.localIP().toString().c_str());
    } else {
        Serial.println("[WiFi] Timeout (will keep retrying in background).");
    }

#if ENABLE_WEB_SERVER
    setupWebServer();
#endif

#if ENABLE_MQTT
    mqttClient.setServer(MQTT_BROKER, MQTT_PORT);
    mqttClient.setBufferSize(1024);
    Serial.printf("[MQTT] Target %s:%d topic=%s\n", MQTT_BROKER, MQTT_PORT, gMqttTopic);
#endif
}

void enqueueTelemetry(const VitalsData& batch) {
    if (!telemetryQueue) return;
    // Drop oldest if queue is full so sensor task never blocks
    if (xQueueSend(telemetryQueue, &batch, 0) != pdTRUE) {
        VitalsData dropped;
        xQueueReceive(telemetryQueue, &dropped, 0);
        xQueueSend(telemetryQueue, &batch, 0);
    }
}

bool isConnected() {
    return WiFi.status() == WL_CONNECTED;
}

const char* deviceId() {
    return gDeviceId;
}

void loop() {
#if ENABLE_WEB_SERVER
    server.handleClient();
#endif

    VitalsData batch;
    bool hasNewBatch = (telemetryQueue != nullptr) &&
                       (xQueueReceive(telemetryQueue, &batch, pdMS_TO_TICKS(10)) == pdTRUE);
    if (hasNewBatch) {
        latestVitals = batch;
    }

    if (!isConnected()) {
        return;
    }

#if ENABLE_MQTT
    if (!mqttClient.connected()) {
        uint32_t now = millis();
        if (now - lastMqttAttemptMs > 5000) {
            lastMqttAttemptMs = now;
            if (mqttClient.connect(gDeviceId)) {
                Serial.printf("[MQTT] Connected as '%s'\n", gDeviceId);
            } else {
                Serial.printf("[MQTT] Connect failed (rc=%d), retrying...\n", mqttClient.state());
            }
        }
    } else {
        mqttClient.loop();
        if (hasNewBatch) {
            String payload = serializeVitalsJson(batch);
            mqttClient.publish(gMqttTopic, payload.c_str());
        }
    }
#endif
}

} // namespace TelemetryNet
