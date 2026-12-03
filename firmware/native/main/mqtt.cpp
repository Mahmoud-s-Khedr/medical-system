#include "runtime.hpp"
#include "sdkconfig.h"
#include "esp_timer.h"
#include "esp_mac.h"
#include "mqtt_client.h"
#include <cstdio>
#include <cstring>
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
char topic[64], ack_topic[64], device[25];
std::atomic<int> ack_subscription{-1};
std::atomic<bool> ack_subscribed{false}, ack_seen{false};
std::atomic<uint32_t> last_ack_ms{0};
std::atomic<int> mqtt_error{0};
std::atomic<int> mqtt_error_type{0}, mqtt_broker_code{0};
bool supported_broker_uri() {
    const char *uri = RAW_MQTT_BROKER_URI;
    for (const char *prefix : {"mqtt://", "mqtts://", "ws://", "wss://"}) {
        size_t length = strlen(prefix);
        if (strncmp(uri, prefix, length) == 0 && uri[length])
            return true;
    }
    return false;
}
void event(void *, esp_event_base_t, int32_t id, void *data) {
    auto e = static_cast<esp_mqtt_event_handle_t>(data);
    if (id == MQTT_EVENT_CONNECTED) {
        mqtt_error = 0;
        mqtt_error_type = 0;
        mqtt_broker_code = 0;
        ack_seen = false;
        ack_subscribed = false;
        xSemaphoreTake(output_mutex, portMAX_DELAY);
        diag.mqtt_connected = true;
        xSemaphoreGive(output_mutex);
        ack_subscription = esp_mqtt_client_subscribe(client, ack_topic, 0);
    } else if (id == MQTT_EVENT_SUBSCRIBED) {
        if (e->msg_id == ack_subscription.load() && e->data_len > 0 &&
            static_cast<unsigned char>(e->data[0]) < 0x80)
            ack_subscribed = true;
    } else if (id == MQTT_EVENT_DATA) {
        // ACKs are non-retained boot-session IDs, never raw sensor data.
        if (!e->retain && e->current_data_offset == 0 && e->total_data_len == 32 &&
            e->data_len == 32 && e->topic_len == static_cast<int>(strlen(ack_topic)) &&
            memcmp(e->topic, ack_topic, e->topic_len) == 0 && memcmp(e->data, session, 32) == 0) {
            last_ack_ms = static_cast<uint32_t>(esp_timer_get_time() / 1000);
            ack_seen = true;
        }
    } else if (id == MQTT_EVENT_ERROR) {
        if (e->error_handle) {
            mqtt_error = e->error_handle->esp_transport_sock_errno;
            mqtt_error_type = e->error_handle->error_type;
            mqtt_broker_code = e->error_handle->connect_return_code;
        }
    } else if (id == MQTT_EVENT_DISCONNECTED) {
        ack_seen = false;
        ack_subscribed = false;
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

void log_transport_status() {
    if (!RAW_MQTT_BROKER_URI[0]) {
        printf("[MQTT] DISABLED: configure native/main/mqtt_config.h and reflash.\n");
    } else if (!supported_broker_uri()) {
        printf("[MQTT] CONFIGURATION ERROR: use mqtt://HOST:1883 for TCP, not tcp://; fix mqtt_config.h and reflash.\n");
    } else if (!diag.wifi_connected.load()) {
        printf("[MQTT] Waiting for Wi-Fi IP address.\n");
    } else if (!diag.mqtt_connected.load()) {
        printf("[MQTT] DISCONNECTED; reconnecting (error type=%d, broker code=%d, socket errno=%d).\n",
               mqtt_error_type.load(), mqtt_broker_code.load(), mqtt_error.load());
    } else {
        printf("[MQTT] CONNECTED to broker; publishing %s.\n", topic);
    }
    if (!diag.wifi_connected.load() || !diag.mqtt_connected.load()) {
        printf("[Backend] UNCONFIRMED: no active MQTT connection.\n");
    } else if (!ack_subscribed.load()) {
        printf("[Backend] UNCONFIRMED: waiting for ACK subscription.\n");
    } else if (!ack_seen.load()) {
        printf("[Backend] WAITING: no stored-batch acknowledgement for this boot.\n");
    } else {
        uint32_t age = static_cast<uint32_t>(esp_timer_get_time() / 1000) - last_ack_ms.load();
        if (age <= 10000)
            printf("[Backend] RECEIVING: stored-batch ACK %lu ms ago.\n", static_cast<unsigned long>(age));
        else
            printf("[Backend] STALE: last stored-batch ACK %lu ms ago; check backend.\n", static_cast<unsigned long>(age));
    }
}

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
    if (!RAW_MQTT_BROKER_URI[0] || !supported_broker_uri())
        return;
    uint8_t mac[6];
    ESP_ERROR_CHECK(esp_efuse_mac_get_default(mac));
    snprintf(device, sizeof(device), "esp32-%02x%02x%02x%02x%02x%02x", mac[0], mac[1], mac[2],
             mac[3], mac[4], mac[5]);
    snprintf(topic, sizeof(topic), "health/%s/raw", device);
    snprintf(ack_topic, sizeof(ack_topic), "health/%s/raw/ack", device);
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
