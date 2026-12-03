#pragma once
#include "raw.hpp"
#include <atomic>
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include "freertos/queue.h"
#include "freertos/semphr.h"
namespace acquisition {
struct Counters {
    std::atomic<uint32_t> ecg_errors{0}, ppg_errors{0}, temp_errors{0}, missed{0};
    std::atomic<uint32_t> overflow{0}, ppg_lost{0}, unknown{0}, records{0}, batches{0};
    std::atomic<uint32_t> disconnected{0}, stale{0}, publish_failures{0};
    std::atomic<bool> mqtt_connected{false};
    std::atomic<bool> ecg{false}, ppg{false}, temp{false};
    std::atomic<bool> wifi_enabled{false}, wifi_connected{false};
    std::atomic<uint32_t> wifi_disconnects{0}, wifi_reason{0}, wifi_error{0};
    raw::Diagnostics snapshot() {
        return {ecg_errors.load(),
                ppg_errors.load(),
                temp_errors.load(),
                missed.load(),
                overflow.load(),
                ppg_lost.load(),
                unknown.load(),
                records.load(),
                batches.load(),
                disconnected.load(),
                stale.load(),
                publish_failures.load(),
                mqtt_connected.load(),
                ecg.load(),
                ppg.load(),
                temp.load(),
                wifi_enabled.load(),
                wifi_connected.load(),
                wifi_disconnects.load(),
                wifi_reason.load(),
                wifi_error.load()};
    }
};
extern Counters diag;
extern QueueHandle_t records;
extern SemaphoreHandle_t output_mutex;
extern raw::Ring<raw::Batch, 10> output;
extern char session[33];
extern TaskHandle_t serialize_task_handle;
void emit(const raw::Record &);
void ecg_task(void *);
void i2c_task(void *);
void batch_task(void *);
void serialize_task(void *);
void mqtt_task(void *);
void start_mqtt();
void log_transport_status();
void start_wifi();
} // namespace acquisition
