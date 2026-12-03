#pragma once
#include "raw.hpp"
#include "esp_err.h"
#include "driver/i2c_master.h"
namespace sensors {
esp_err_t ecg_init();
esp_err_t ecg_read(raw::Ecg &);
void bus_init();
esp_err_t ppg_init();
const char *ppg_debug_reason();
uint32_t ppg_timestamp_adjustments();
uint32_t ppg_timestamp_deferrals();
esp_err_t temperature_init();
esp_err_t temperature_read(raw::Temperature &);
// Callback preserves each pair; overflow count is a lower bound (saturates at 31).
esp_err_t ppg_drain(void (*emit)(const raw::Record &), uint8_t &overflow);
} // namespace sensors
