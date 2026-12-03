#include "runtime.hpp"
#include <cstdio>
#include <cstring>
#include "esp_event.h"
#include "esp_netif.h"
#include "esp_wifi.h"
#include "nvs_flash.h"
#if __has_include("wifi_credentials.h")
#include "wifi_credentials.h"
#else
#include "wifi_credentials.example.h"
#endif

namespace acquisition {
namespace {
constexpr char ssid[] = TEST_WIFI_SSID;
constexpr char password[] = TEST_WIFI_PASSWORD;
static_assert(sizeof(ssid) - 1 <= 32, "Wi-Fi SSID must fit in 32 bytes");
static_assert(sizeof(password) - 1 <= 64, "Wi-Fi password must fit in 64 bytes");
TaskHandle_t worker;
esp_netif_t *station;

const char *disconnect_reason(uint32_t reason) {
    switch (reason) {
    case 0: return "not connected yet";
    case WIFI_REASON_NO_AP_FOUND: return "network not found; check SSID, 2.4 GHz, and range";
    case WIFI_REASON_AUTH_FAIL: return "authentication failed; check password and router security";
    case WIFI_REASON_4WAY_HANDSHAKE_TIMEOUT:
    case WIFI_REASON_HANDSHAKE_TIMEOUT: return "security handshake timed out; check password and signal";
    case WIFI_REASON_BEACON_TIMEOUT: return "router signal lost";
    case WIFI_REASON_NO_AP_FOUND_W_COMPATIBLE_SECURITY:
    case WIFI_REASON_NO_AP_FOUND_IN_AUTHMODE_THRESHOLD: return "network security does not match configuration";
    default: return "router disconnected; see ESP-IDF Wi-Fi reason code";
    }
}

void event(void *, esp_event_base_t base, int32_t id, void *data) {
    if (base == WIFI_EVENT && id == WIFI_EVENT_STA_START) {
        xTaskNotifyGive(worker);
    } else if (base == WIFI_EVENT && id == WIFI_EVENT_STA_CONNECTED) {
        xTaskNotifyGive(worker);
    } else if (base == WIFI_EVENT && id == WIFI_EVENT_STA_DISCONNECTED) {
        diag.wifi_connected = false;
        ++diag.wifi_disconnects;
        diag.wifi_reason = static_cast<wifi_event_sta_disconnected_t *>(data)->reason;
        xTaskNotifyGive(worker);
    } else if (base == IP_EVENT && id == IP_EVENT_STA_GOT_IP) {
        diag.wifi_error = 0;
        diag.wifi_reason = 0;
        diag.wifi_connected = true;
        xTaskNotifyGive(worker);
    } else if (base == IP_EVENT && id == IP_EVENT_STA_LOST_IP) {
        diag.wifi_connected = false;
        xTaskNotifyGive(worker);
    }
}

esp_err_t initialize() {
    // Do not erase NVS on failure: other device data may live there later.
    esp_err_t err = nvs_flash_init();
    if (err != ESP_OK)
        return err;
    err = esp_netif_init();
    if (err != ESP_OK)
        return err;
    err = esp_event_loop_create_default();
    if (err != ESP_OK)
        return err;
    station = esp_netif_create_default_wifi_sta();
    if (!station)
        return ESP_ERR_NO_MEM;
    wifi_init_config_t init = WIFI_INIT_CONFIG_DEFAULT();
    err = esp_wifi_init(&init);
    if (err != ESP_OK)
        return err;
    err = esp_event_handler_register(WIFI_EVENT, ESP_EVENT_ANY_ID, event, nullptr);
    if (err != ESP_OK)
        return err;
    err = esp_event_handler_register(IP_EVENT, ESP_EVENT_ANY_ID, event, nullptr);
    if (err != ESP_OK)
        return err;
    // Credentials are compiled in for testing; do not also save them to NVS.
    err = esp_wifi_set_storage(WIFI_STORAGE_RAM);
    if (err != ESP_OK)
        return err;
    wifi_config_t config = {};
    memcpy(config.sta.ssid, ssid, sizeof(ssid) - 1);
    memcpy(config.sta.password, password, sizeof(password) - 1);
    config.sta.threshold.authmode = password[0] ? WIFI_AUTH_WPA2_PSK : WIFI_AUTH_OPEN;
    config.sta.sae_pwe_h2e = WPA3_SAE_PWE_BOTH;
    err = esp_wifi_set_mode(WIFI_MODE_STA);
    if (err != ESP_OK)
        return err;
    err = esp_wifi_set_config(WIFI_IF_STA, &config);
    if (err != ESP_OK)
        return err;
    return esp_wifi_start();
}

void wifi_task(void *) {
    worker = xTaskGetCurrentTaskHandle();
    esp_err_t err = initialize();
    if (err != ESP_OK) {
        diag.wifi_error = err;
        printf("[WiFi] Initialization failed: %s (0x%x); fix the cause and reboot.\n",
               esp_err_to_name(err), static_cast<unsigned>(err));
        // Keep the handle valid if initialization registered an event callback.
        vTaskSuspend(nullptr);
    }
    bool first = true;
    while (true) {
        // Report status independently of MQTT, even when the broker is unreachable.
        // UART stays in this low-priority worker, outside acquisition and callbacks.
        ulTaskNotifyTake(pdTRUE, pdMS_TO_TICKS(10000));
        log_transport_status();
        wifi_ap_record_t access_point = {};
        if (esp_wifi_sta_get_ap_info(&access_point) == ESP_OK) {
            esp_netif_ip_info_t ip = {};
            if (diag.wifi_connected.load() && esp_netif_get_ip_info(station, &ip) == ESP_OK) {
                printf("[WiFi] CONNECTED IP=" IPSTR " gateway=" IPSTR " RSSI=%d dBm\n",
                       IP2STR(&ip.ip), IP2STR(&ip.gw), access_point.rssi);
            } else {
                printf("[WiFi] Associated with router; waiting for DHCP IP address.\n");
            }
            continue;
        }
        printf("[WiFi] DISCONNECTED reason=%lu (%s).\n",
               static_cast<unsigned long>(diag.wifi_reason.load()),
               disconnect_reason(diag.wifi_reason.load()));
        if (!first)
            vTaskDelay(pdMS_TO_TICKS(5000));
        first = false;
        if (diag.wifi_connected.load())
            continue;
        printf("[WiFi] Connecting to configured network (%s).\n", password[0] ? "WPA2/WPA3" : "open; no password");
        err = esp_wifi_connect();
        if (err != ESP_OK) {
            diag.wifi_error = err;
            printf("[WiFi] Connect failed: %s (0x%x); retrying in 5 seconds.\n",
                   esp_err_to_name(err), static_cast<unsigned>(err));
            xTaskNotifyGive(worker);
        }
    }
}
} // namespace

void start_wifi() {
    if (!ssid[0]) {
        printf("[WiFi] DISABLED: set TEST_WIFI_SSID in native/main/wifi_credentials.h and reflash.\n");
        return;
    }
    diag.wifi_enabled = true;
    if (xTaskCreate(wifi_task, "wifi_setup", 4096, nullptr, 1, nullptr) != pdPASS) {
        diag.wifi_error = ESP_ERR_NO_MEM;
        printf("[WiFi] Setup task could not start: out of memory.\n");
    }
}
} // namespace acquisition
