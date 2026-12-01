#include "driver/uart.h"
#include "runtime.hpp"
#include "sensors.hpp"
#include "sdkconfig.h"
#include "esp_timer.h"
namespace acquisition {
void serial_task(void *) {
    static raw::Batch batch;
    static char json[12288];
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
        xSemaphoreTake(output_mutex, portMAX_DELAY);
        bool have = output.pop(batch);
        // Snapshot losses at dequeue under the same lock as oldest-batch
        // discard, so a later loss cannot be reported ahead of its sequence gap.
        if (have)
            batch.diagnostics.dropped_output_batches = diag.batches.load();
        xSemaphoreGive(output_mutex);
        if (!have) {
            ulTaskNotifyTake(pdTRUE, portMAX_DELAY);
            continue;
        }
        uint64_t start = esp_timer_get_time();
        size_t n = raw::serialize(batch, session, json, sizeof(json));
        uint32_t elapsed = esp_timer_get_time() - start;
        if (elapsed > diag.serialize_max.load())
            diag.serialize_max = elapsed;
        if (!n) {
            ++diag.batches;
            continue;
        }
        size_t sent = 0;
        start = esp_timer_get_time();
        while (sent < n) {
            int written = uart_write_bytes(UART_NUM_0, json + sent, n - sent);
            if (written <= 0) {
                ++diag.batches;
                break;
            }
            sent += written;
        }
        elapsed = esp_timer_get_time() - start;
        if (elapsed > diag.write_max.load())
            diag.write_max = elapsed;
    }
}
} // namespace acquisition
