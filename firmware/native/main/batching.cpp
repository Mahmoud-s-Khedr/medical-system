#include "runtime.hpp"
#include "sensors.hpp"
#include "sdkconfig.h"
#include "esp_timer.h"
namespace acquisition {
void batch_task(void *) {
    // Static: batches are deliberately kept off the task's small stack.
    static raw::Batch batch;
    TickType_t next = xTaskGetTickCount();
    uint64_t seq = 0;
    while (true) {
        vTaskDelayUntil(&next, pdMS_TO_TICKS(20));
        batch.count = 0;
        batch.sequence = seq++;
        raw::Record r;
        while (xQueueReceive(records, &r, 0) == pdTRUE) {
            if (batch.count < raw::capacity)
                batch.records[batch.count++] = r;
            else
                ++diag.records;
        }
        batch.end_us = esp_timer_get_time();
        batch.diagnostics = diag.snapshot();
        xSemaphoreTake(output_mutex, portMAX_DELAY);
        if (!diag.mqtt_connected.load())
            ++diag.disconnected;
        else if (output.push(batch))
            ++diag.batches;
        xSemaphoreGive(output_mutex);
        xTaskNotifyGive(serialize_task_handle);
    }
}
} // namespace acquisition
