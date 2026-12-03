#include "i2c_bus.hpp"
#include "driver/gpio.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
namespace sensors {
i2c_master_dev_handle_t ppg, temp;
namespace {
i2c_master_bus_handle_t bus;
I2cDebugSnapshot debug;
portMUX_TYPE debug_lock = portMUX_INITIALIZER_UNLOCKED;
esp_err_t record_result(i2c_master_dev_handle_t dev, uint8_t reg, bool writing, esp_err_t error) {
    if (error != ESP_OK) {
        portENTER_CRITICAL(&debug_lock);
        auto &trace = dev == ppg ? debug.ppg : debug.temperature;
        ++trace.failures;
        trace.error = error;
        trace.reg = reg;
        trace.writing = writing;
        portEXIT_CRITICAL(&debug_lock);
    }
    return error;
}
}
I2cDebugSnapshot i2c_debug_snapshot() {
    portENTER_CRITICAL(&debug_lock);
    auto snapshot = debug;
    portEXIT_CRITICAL(&debug_lock);
    return snapshot;
}
esp_err_t probe_temperature() {
    auto error = i2c_master_probe(bus, temperature_i2c_address, 20);
    portENTER_CRITICAL(&debug_lock);
    debug.temperature_probe = error;
    debug.temperature_probed = true;
    portEXIT_CRITICAL(&debug_lock);
    return error;
}
esp_err_t write(i2c_master_dev_handle_t dev, uint8_t reg, uint8_t value) {
    uint8_t b[] = {reg, value};
    return record_result(dev, reg, true, i2c_master_transmit(dev, b, 2, 20));
}
esp_err_t read(i2c_master_dev_handle_t dev, uint8_t reg, uint8_t *b, size_t n) {
    return record_result(dev, reg, false, i2c_master_transmit_receive(dev, &reg, 1, b, n, 20));
}
void bus_init() {
    i2c_master_bus_config_t cfg = {};
    cfg.i2c_port = I2C_NUM_0;
    cfg.sda_io_num = GPIO_NUM_8;
    cfg.scl_io_num = GPIO_NUM_9;
    cfg.clk_source = I2C_CLK_SRC_DEFAULT;
    cfg.glitch_ignore_cnt = 7;
    cfg.flags.enable_internal_pullup = true;
    ESP_ERROR_CHECK(i2c_new_master_bus(&cfg, &bus));
    i2c_device_config_t dev = {};
    dev.dev_addr_length = I2C_ADDR_BIT_LEN_7;
    dev.scl_speed_hz = 400000;
    dev.device_address = 0x57;
    ESP_ERROR_CHECK(i2c_master_bus_add_device(bus, &dev, &ppg));
    dev.device_address = temperature_i2c_address;
    ESP_ERROR_CHECK(i2c_master_bus_add_device(bus, &dev, &temp));
    // Address-only probes, once at boot, on the same task that owns transactions.
    // No sensor registers or addresses are changed by the scan.
    I2cDebugSnapshot scan;
    scan.idle_sda = gpio_get_level(GPIO_NUM_8);
    scan.idle_scl = gpio_get_level(GPIO_NUM_9);
    for (unsigned address = 0x08; address <= 0x77; ++address) {
        auto error = i2c_master_probe(bus, address, 20);
        if (error == ESP_OK)
            scan.found[address / 32] |= uint32_t(1) << (address % 32);
        else if (error == ESP_ERR_TIMEOUT)
            ++scan.timeouts;
        else if (error != ESP_ERR_NOT_FOUND)
            ++scan.other_errors;
        vTaskDelay(1);
    }
    scan.scanned = true;
    portENTER_CRITICAL(&debug_lock);
    debug = scan;
    portEXIT_CRITICAL(&debug_lock);
}
} // namespace sensors
