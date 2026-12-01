#include "sensors.hpp"
#include "esp_adc/adc_oneshot.h"
#include "driver/gpio.h"
#include "esp_timer.h"
namespace sensors {
static adc_oneshot_unit_handle_t adc;
esp_err_t ecg_init() {
    gpio_config_t pins = {};
    pins.pin_bit_mask = (1ULL << 5) | (1ULL << 6);
    pins.mode = GPIO_MODE_INPUT;
    esp_err_t e = gpio_config(&pins);
    if (e != ESP_OK)
        return e;
    adc_oneshot_unit_init_cfg_t cfg = {};
    cfg.unit_id = ADC_UNIT_1;
    e = adc_oneshot_new_unit(&cfg, &adc);
    if (e != ESP_OK)
        return e;
    adc_oneshot_chan_cfg_t channel = {};
    channel.atten = ADC_ATTEN_DB_12;
    channel.bitwidth = ADC_BITWIDTH_12;
    return adc_oneshot_config_channel(adc, ADC_CHANNEL_3, &channel); // GPIO4
}
esp_err_t ecg_read(raw::Ecg &r) {
    int value;
    auto e = adc_oneshot_read(adc, ADC_CHANNEL_3, &value);
    r.t_us = esp_timer_get_time();
    r.lo_plus = gpio_get_level(GPIO_NUM_5);
    r.lo_minus = gpio_get_level(GPIO_NUM_6);
    if (e == ESP_OK)
        r.adc = value;
    return e;
}
} // namespace sensors
