#include "runtime.hpp"
#include "sensors.hpp"
#include "sensor_debug.hpp"
#include "sdkconfig.h"
#include "esp_timer.h"
namespace acquisition {
void emit(const raw::Record &r) {
    debug_sensor_record(r);
    if (xQueueSend(records, &r, 0) != pdTRUE)
        ++diag.records;
}
// Timer callback only wakes a task. ADC, I2C and serial never run in the timer.
void wake(void *task) {
    xTaskNotifyGive(static_cast<TaskHandle_t>(task));
}
void ecg_task(void *) {
    auto error = sensors::ecg_init();
    debug_sensor_error(raw::Record::ECG, error, "init");
    diag.ecg = error == ESP_OK;
    if (!diag.ecg)
        ++diag.ecg_errors;
    esp_timer_handle_t timer;
    esp_timer_create_args_t cfg = {};
    cfg.callback = wake;
    cfg.arg = xTaskGetCurrentTaskHandle();
    cfg.name = "ecg_2ms";
    cfg.skip_unhandled_events = true;
    ESP_ERROR_CHECK(esp_timer_create(&cfg, &timer));
    uint64_t deadline = esp_timer_get_time() + 2000;
    ESP_ERROR_CHECK(esp_timer_start_periodic(timer, 2000));
#ifdef CONFIG_RAW_TEST_STALLS
    bool stalled = false;
#endif
    while (true) {
#ifdef CONFIG_RAW_TEST_STALLS
        if (!stalled && esp_timer_get_time() > 2000000) {
            stalled = true;
            vTaskDelay((25 * configTICK_RATE_HZ + 999) / 1000);
        }
#endif
        ulTaskNotifyTake(pdTRUE, portMAX_DELAY);
        uint64_t now = esp_timer_get_time();
        // Skip elapsed slots; acquire exactly once after waking, never catch up.
        if (now < deadline)
            continue; // Ignore stale/coalesced timer notifications.
        diag.missed += raw::advance_deadline(now, deadline);
        if (!diag.ecg)
            continue;
        raw::Record r = {};
        r.kind = raw::Record::ECG;
        error = sensors::ecg_read(r.ecg);
        if (error == ESP_OK)
            emit(r);
        else {
            debug_sensor_error(raw::Record::ECG, error, "read");
            ++diag.ecg_errors;
        }
    }
}
void i2c_task(void *) {
    sensors::bus_init();
    uint64_t ppg_retry = 0, temp_retry = 0, temp_next = 0;
#ifdef CONFIG_RAW_TEST_STALLS
    bool stalled = false;
#endif
    while (true) {
        uint64_t now = esp_timer_get_time();
#ifdef CONFIG_RAW_TEST_STALLS
        if (!stalled && now > 3000000) {
            stalled = true;
            vTaskDelay(pdMS_TO_TICKS(500));
        }
#endif
        if (!diag.ppg && now >= ppg_retry) {
            auto error = sensors::ppg_init();
            debug_sensor_error(raw::Record::PPG, error, "init");
            diag.ppg = error == ESP_OK;
            ppg_retry = esp_timer_get_time() + 2000000;
            if (!diag.ppg)
                ++diag.ppg_errors;
        }
        if (!diag.temp && now >= temp_retry) {
            auto error = sensors::temperature_init();
            debug_sensor_error(raw::Record::TEMP, error, "init");
            diag.temp = error == ESP_OK;
            temp_retry = esp_timer_get_time() + 2000000;
            if (!diag.temp)
                ++diag.temp_errors;
        }
        if (diag.ppg) {
            uint8_t overflow;
            auto e = sensors::ppg_drain(emit, overflow);
            if (overflow) {
                ++diag.overflow;
                diag.ppg_lost += overflow;
                ++diag.unknown;
            }
            if (e != ESP_OK) {
                debug_sensor_error(raw::Record::PPG, e, "FIFO read");
                ++diag.ppg_errors;
                ++diag.unknown;
                diag.ppg = false;
                ppg_retry = esp_timer_get_time() + 2000000;
            }
        }
        if (diag.temp && now >= temp_next) {
            raw::Record r = {};
            r.kind = raw::Record::TEMP;
            auto error = sensors::temperature_read(r.temp);
            if (error == ESP_OK)
                emit(r);
            else {
                debug_sensor_error(raw::Record::TEMP, error, "read");
                ++diag.temp_errors;
                diag.temp = false;
                temp_retry = esp_timer_get_time() + 2000000;
            }
            temp_next = esp_timer_get_time() + 1000000;
        }
        vTaskDelay(pdMS_TO_TICKS(10));
    }
}
} // namespace acquisition
