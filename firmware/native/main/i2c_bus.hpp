#pragma once
#include "sensors.hpp"
namespace sensors {
extern i2c_master_dev_handle_t ppg, temp;
esp_err_t write(i2c_master_dev_handle_t, uint8_t reg, uint8_t value);
esp_err_t read(i2c_master_dev_handle_t, uint8_t reg, uint8_t *bytes, size_t count);
} // namespace sensors
