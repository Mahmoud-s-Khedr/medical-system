#include "runtime.hpp"
#include "sdkconfig.h"
#if !defined(CONFIG_SPIRAM_MODE_QUAD) || !defined(CONFIG_ESPTOOLPY_FLASHSIZE_8MB)
#error "N8R2 requires 8MB flash and quad PSRAM"
#endif
#include <cstdio>
#include "esp_random.h"
#include "driver/uart.h"
namespace acquisition {
Counters diag;
QueueHandle_t records;
SemaphoreHandle_t output_mutex;
raw::Ring<raw::Batch, 10> output;
char session[33];
TaskHandle_t serial_task_handle;
} // namespace acquisition
using namespace acquisition;
extern "C" void app_main() {
    uint8_t boot[16];
    esp_fill_random(boot, sizeof(boot));
    for (size_t i = 0; i < sizeof(boot); i++)
        snprintf(session + 2 * i, 3, "%02x", boot[i]);
    uart_config_t cfg = {};
    cfg.baud_rate = 921600;
    cfg.data_bits = UART_DATA_8_BITS;
    cfg.parity = UART_PARITY_DISABLE;
    cfg.stop_bits = UART_STOP_BITS_1;
    cfg.flow_ctrl = UART_HW_FLOWCTRL_DISABLE;
    cfg.source_clk = UART_SCLK_DEFAULT;
    ESP_ERROR_CHECK(uart_driver_install(UART_NUM_0, 256, 4096, 0, nullptr, 0));
    ESP_ERROR_CHECK(uart_param_config(UART_NUM_0, &cfg));
    uint32_t actual_baud = 0;
    ESP_ERROR_CHECK(uart_get_baudrate(UART_NUM_0, &actual_baud));
    configASSERT(actual_baud > 900000 && actual_baud < 940000);
    records = xQueueCreate(256, sizeof(raw::Record));
    output_mutex = xSemaphoreCreateMutex();
    configASSERT(records && output_mutex);
    configASSERT(xTaskCreate(serial_task, "serial", 4096, nullptr, 2, &serial_task_handle) ==
                 pdPASS);
    configASSERT(xTaskCreate(ecg_task, "ecg", 4096, nullptr, 10, nullptr) == pdPASS);
    configASSERT(xTaskCreate(i2c_task, "i2c", 4096, nullptr, 5, nullptr) == pdPASS);
    configASSERT(xTaskCreate(batch_task, "batch", 4096, nullptr, 6, nullptr) == pdPASS);
    start_wifi();
}
