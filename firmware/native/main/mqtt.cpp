#include "runtime.hpp"
#include "sdkconfig.h"
#include "esp_timer.h"
#include "esp_mac.h"
#include "mqtt_client.h"
#include <cstdio>
#if __has_include("mqtt_config.h")
#include "mqtt_config.h"
#else
#include "mqtt_config.example.h"
#endif

namespace acquisition {
namespace {
// One serialized frame plus one in each worker; all memory is statically bounded.
struct Frame {
    uint64_t end_us;
    uint32_t generation;
    size_t size;
    raw::Diagnostics diagnostics;
    char json[12288];
};
QueueHandle_t frames;
esp_mqtt_client_handle_t client;
std::atomic<uint32_t> generation{0};
char topic[64], device[25];
void event(void *, esp_event_base_t, int32_t id, void *) {
    if (id == MQTT_EVENT_CONNECTED) {
        xSemaphoreTake(output_mutex, portMAX_DELAY);
        diag.mqtt_connected = true;
        xSemaphoreGive(output_mutex);
    } else if (id == MQTT_EVENT_DISCONNECTED) {
        xSemaphoreTake(output_mutex, portMAX_DELAY);
        diag.mqtt_connected = false;
        ++generation;
        diag.disconnected.fetch_add(output.clear());
        xSemaphoreGive(output_mutex);
        // Drain without resetting a queue that may have a blocked serializer.
        static Frame discarded;
        while (xQueueReceive(frames, &discarded, 0) == pdTRUE)
            ++diag.disconnected;
    }
}
} // namespace

void serialize_task(void *) {
    static raw::Batch batch;
    static Frame frame;
    while (true) {
        xSemaphoreTake(output_mutex, portMAX_DELAY);
        bool have = output.pop(batch);
        frame.generation = generation.load();
        if (have) {
            // Ring losses belong to this dequeue position. Later ring overflow
            // must not be reported before its sequence gap reaches the publisher.
            batch.diagnostics.dropped_output_batches = diag.batches.load();
        }
        xSemaphoreGive(output_mutex);
        if (!have) {
            ulTaskNotifyTake(pdTRUE, portMAX_DELAY);
            continue;
        }
        if (!diag.mqtt_connected.load()) {
            ++diag.disconnected;
            continue;
        }
        frame.end_us = batch.end_us;
        frame.diagnostics = batch.diagnostics;
        frame.size = raw::serialize_prefix(batch, session, frame.json, sizeof(frame.json));
        if (!frame.size) {
            ++diag.publish_failures;
            continue;
        }
        // Never hold the ring lock while waiting for a slow publisher.
        xQueueSend(frames, &frame, portMAX_DELAY);
    }
}

void mqtt_task(void *) {
    static Frame frame;
#ifdef CONFIG_RAW_TEST_STALLS
    bool stalled = false;
#endif
    while (true) {
#ifdef CONFIG_RAW_TEST_STALLS
        if (!stalled && esp_timer_get_time() > 4000000) {
            stalled = true;
            vTaskDelay(pdMS_TO_TICKS(500));
        }
#endif
        if (xQueueReceive(frames, &frame, portMAX_DELAY) != pdTRUE)
            continue;
        auto decision =
            raw::publication(esp_timer_get_time(), frame.end_us, diag.mqtt_connected.load(),
                             frame.generation, generation.load());
        if (decision == raw::PublishDecision::disconnected) {
            ++diag.disconnected;
            continue;
        }
        if (decision == raw::PublishDecision::stale) {
            ++diag.stale;
            continue;
        }
        // Earlier queued frames have now been published or discarded. Finalize
        // their transport losses here, retaining acquisition and ring snapshots.
        frame.diagnostics.mqtt_connected = true;
        frame.diagnostics.mqtt_disconnected_discards = diag.disconnected.load();
        frame.diagnostics.mqtt_stale_discards = diag.stale.load();
        frame.diagnostics.mqtt_publish_failures = diag.publish_failures.load();
        size_t size = raw::finish_serialization(frame.diagnostics, frame.json, sizeof(frame.json),
                                                frame.size);
        if (!size) {
            ++diag.publish_failures;
            continue;
        }
        // QoS 0, non-retained, immediate publish: never enqueue to an offline outbox.
        if (esp_mqtt_client_publish(client, topic, frame.json, size, 0, 0) < 0)
            ++diag.publish_failures;
    }
}

void start_mqtt() {
    frames = xQueueCreate(1, sizeof(Frame));
    configASSERT(frames);
    if (!RAW_MQTT_BROKER_URI[0])
        return;
    uint8_t mac[6];
    ESP_ERROR_CHECK(esp_efuse_mac_get_default(mac));
    snprintf(device, sizeof(device), "esp32-%02x%02x%02x%02x%02x%02x", mac[0], mac[1], mac[2],
             mac[3], mac[4], mac[5]);
    snprintf(topic, sizeof(topic), "health/%s/raw", device);
    // Wi-Fi owns netif and event-loop initialization. Start only after it has IP.
    configASSERT(xTaskCreate(
                     [](void *) {
                         while (!diag.wifi_connected.load())
                             vTaskDelay(pdMS_TO_TICKS(100));
                         esp_mqtt_client_config_t cfg = {};
                         cfg.broker.address.uri = RAW_MQTT_BROKER_URI;
                         cfg.credentials.client_id = device;
                         cfg.session.protocol_ver = MQTT_PROTOCOL_V_3_1_1;
                         cfg.network.timeout_ms = 1000;
                         cfg.network.reconnect_timeout_ms = 1000;
                         cfg.buffer.out_size = 16384; // One write, no payload fragmentation.
                         cfg.task.priority = 1;
                         client = esp_mqtt_client_init(&cfg);
                         configASSERT(client);
                         ESP_ERROR_CHECK(esp_mqtt_client_register_event(client, MQTT_EVENT_ANY,
                                                                        event, nullptr));
                         ESP_ERROR_CHECK(esp_mqtt_client_start(client));
                         configASSERT(xTaskCreate(mqtt_task, "mqtt_publish", 4096, nullptr, 2,
                                                  nullptr) == pdPASS);
                         vTaskDelete(nullptr);
                     },
                     "mqtt_setup", 4096, nullptr, 1, nullptr) == pdPASS);
}
} // namespace acquisition
