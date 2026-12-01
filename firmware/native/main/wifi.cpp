#include "runtime.hpp"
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

void event(void *, esp_event_base_t base, int32_t id, void *data) {
    if (base == WIFI_EVENT && id == WIFI_EVENT_STA_START) {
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
    } else if (base == IP_EVENT && id == IP_EVENT_STA_LOST_IP) {
        diag.wifi_connected = false;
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
    if (!esp_netif_create_default_wifi_sta())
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
        // Keep the handle valid if initialization registered an event callback.
        vTaskSuspend(nullptr);
    }
    bool first = true;
    while (true) {
        ulTaskNotifyTake(pdTRUE, portMAX_DELAY);
        if (!first)
            vTaskDelay(pdMS_TO_TICKS(5000));
        first = false;
        if (diag.wifi_connected.load())
            continue;
        err = esp_wifi_connect();
        if (err != ESP_OK) {
            diag.wifi_error = err;
            xTaskNotifyGive(worker);
        }
    }
}
} // namespace

void start_wifi() {
    if (!ssid[0])
        return;
    diag.wifi_enabled = true;
    if (xTaskCreate(wifi_task, "wifi_setup", 4096, nullptr, 1, nullptr) != pdPASS)
        diag.wifi_error = ESP_ERR_NO_MEM;
}
} // namespace acquisition
