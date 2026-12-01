#include "i2c_bus.hpp"
#include "driver/gpio.h"
namespace sensors {
i2c_master_dev_handle_t ppg, temp;
esp_err_t write(i2c_master_dev_handle_t dev, uint8_t reg, uint8_t value) {
    uint8_t b[] = {reg, value};
    return i2c_master_transmit(dev, b, 2, 20);
}
esp_err_t read(i2c_master_dev_handle_t dev, uint8_t reg, uint8_t *b, size_t n) {
    return i2c_master_transmit_receive(dev, &reg, 1, b, n, 20);
}
void bus_init() {
    i2c_master_bus_config_t cfg = {};
    cfg.i2c_port = I2C_NUM_0;
    cfg.sda_io_num = GPIO_NUM_8;
    cfg.scl_io_num = GPIO_NUM_9;
    cfg.clk_source = I2C_CLK_SRC_DEFAULT;
    cfg.glitch_ignore_cnt = 7;
    cfg.flags.enable_internal_pullup = true;
    i2c_master_bus_handle_t bus;
    ESP_ERROR_CHECK(i2c_new_master_bus(&cfg, &bus));
    i2c_device_config_t dev = {};
    dev.dev_addr_length = I2C_ADDR_BIT_LEN_7;
    dev.scl_speed_hz = 400000;
    dev.device_address = 0x57;
    ESP_ERROR_CHECK(i2c_master_bus_add_device(bus, &dev, &ppg));
    dev.device_address = 0x48;
    ESP_ERROR_CHECK(i2c_master_bus_add_device(bus, &dev, &temp));
}
} // namespace sensors
