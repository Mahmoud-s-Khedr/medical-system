#include "runtime.hpp"
#include "sensor_debug.hpp"
#include "sdkconfig.h"
#if !defined(CONFIG_SPIRAM_MODE_OCT) || !defined(CONFIG_ESPTOOLPY_FLASHSIZE_16MB)
#error "N16R8 requires 16MB flash and octal PSRAM"
#endif
#include <cstdio>
#include "esp_random.h"

namespace acquisition {
Counters diag;
QueueHandle_t records;
SemaphoreHandle_t output_mutex;
raw::Ring<raw::Batch, 10> output;
char session[33];
TaskHandle_t serialize_task_handle;
} // namespace acquisition
using namespace acquisition;
extern "C" void app_main() {
    uint8_t boot[16];
    esp_fill_random(boot, sizeof(boot));
    for (size_t i = 0; i < sizeof(boot); i++)
        snprintf(session + 2 * i, 3, "%02x", boot[i]);
    records = xQueueCreate(256, sizeof(raw::Record));
    output_mutex = xSemaphoreCreateMutex();
    configASSERT(records && output_mutex);
    start_wifi();
    start_mqtt();
    configASSERT(xTaskCreate(serialize_task, "serialize", 4096, nullptr, 2, &serialize_task_handle) ==
                 pdPASS);
    configASSERT(xTaskCreate(ecg_task, "ecg", 4096, nullptr, 10, nullptr) == pdPASS);
    configASSERT(xTaskCreate(i2c_task, "i2c", 4096, nullptr, 5, nullptr) == pdPASS);
    configASSERT(xTaskCreate(batch_task, "batch", 4096, nullptr, 6, nullptr) == pdPASS);
    BaseType_t debug_started = xTaskCreate(sensor_debug_task, "sensor_debug", 4096, nullptr, 1, nullptr);
    ESP_ERROR_CHECK(debug_started == pdPASS ? ESP_OK : ESP_ERR_NO_MEM);
}
