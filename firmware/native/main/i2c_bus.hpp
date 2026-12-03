#pragma once
#include "sensors.hpp"
#if __has_include("sensor_config.h")
#include "sensor_config.h"
#else
#include "sensor_config.example.h"
#endif
namespace sensors {
constexpr uint8_t temperature_i2c_address = RAW_TEMPERATURE_I2C_ADDRESS;
static_assert(RAW_TEMPERATURE_I2C_ADDRESS >= 0x40 && RAW_TEMPERATURE_I2C_ADDRESS <= 0x5f,
              "MAX30205 requires a 7-bit address in 0x40..0x5f");
extern i2c_master_dev_handle_t ppg, temp;
struct I2cTransactionDebug {
    uint32_t failures = 0;
    esp_err_t error = ESP_OK;
    uint8_t reg = 0;
    bool writing = false;
};
struct I2cDebugSnapshot {
    bool scanned = false;
    uint32_t found[4] = {};
    uint32_t timeouts = 0, other_errors = 0;
    int idle_sda = -1, idle_scl = -1;
    esp_err_t temperature_probe = ESP_OK;
    bool temperature_probed = false;
    I2cTransactionDebug ppg, temperature;
};
I2cDebugSnapshot i2c_debug_snapshot();
esp_err_t probe_temperature();
esp_err_t write(i2c_master_dev_handle_t, uint8_t reg, uint8_t value);
esp_err_t read(i2c_master_dev_handle_t, uint8_t reg, uint8_t *bytes, size_t count);
} // namespace sensors
