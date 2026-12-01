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
    std::atomic<uint32_t> serialize_max{0}, write_max{0};
    std::atomic<bool> ecg{false}, ppg{false}, temp{false};
    raw::Diagnostics snapshot() {
        return {ecg_errors.load(),ppg_errors.load(),temp_errors.load(),missed.load(),
                overflow.load(),ppg_lost.load(),unknown.load(),records.load(),batches.load(),
                serialize_max.load(),write_max.load(),ecg.load(),ppg.load(),temp.load()};
    }
};
extern Counters diag;
extern QueueHandle_t records;
extern SemaphoreHandle_t output_mutex;
extern raw::Ring<raw::Batch,10> output;
extern char session[33];
extern TaskHandle_t serial_task_handle;
void emit(const raw::Record&);
void ecg_task(void*);
void i2c_task(void*);
void batch_task(void*);
void serial_task(void*);
}
