#include "i2c_bus.hpp"
#include "esp_timer.h"
namespace sensors {
esp_err_t temperature_init() {
    auto error = probe_temperature();
    if (error != ESP_OK)
        return error;
    return write(temp, 0x01, 0);
}
esp_err_t temperature_read(raw::Temperature &r) {
    uint8_t b[2];
    auto e = read(temp, 0, b, 2);
    if (e == ESP_OK) {
        r.raw = raw::decode_temperature(b);
        r.t_us = esp_timer_get_time();
    }
    return e;
}
} // namespace sensors
