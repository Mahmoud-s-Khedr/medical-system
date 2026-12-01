#include "i2c_bus.hpp"
#include "esp_timer.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
namespace sensors {
static uint64_t last_ppg;
esp_err_t ppg_init() {
    uint8_t id;
    auto e = read(ppg, 0xff, &id, 1);
    if (e != ESP_OK)
        return e;
    // Shared by MAX3010x models: compatibility check, not unique model identification.
    if (id != 0x15)
        return ESP_ERR_NOT_FOUND;
    e = write(ppg, 0x09, 0x40);
    if (e != ESP_OK)
        return e;
    vTaskDelay(pdMS_TO_TICKS(10));
    uint8_t mode;
    e = read(ppg, 0x09, &mode, 1);
    if (e != ESP_OK || (mode & 0x40))
        return ESP_ERR_INVALID_STATE;
    // FIFO averaging=1, rollover disabled: overflow counter reports rejected pairs.
    // 0x27: 4096 nA range, 100 red/IR pairs/s, 411 us pulses (18-bit).
    // MAX30102 has two LED channels; 0x0e is reserved and must not be written.
    const uint8_t settings[][2] = {{0x08, 0x00}, {0x0a, 0x27}, {0x0c, 0x1f}, {0x0d, 0x1f},
                                  {0x04, 0},    {0x05, 0},    {0x06, 0},    {0x09, 0x03}};
    for (auto &s : settings) {
        e = write(ppg, s[0], s[1]);
        if (e != ESP_OK)
            return e;
    }
    last_ppg = 0;
    return ESP_OK;
}
esp_err_t ppg_drain(void (*emit)(const raw::Record &), uint8_t &overflow) {
    uint8_t ptr[3];
    overflow = 0;
    auto e = read(ppg, 0x04, ptr, 3);
    if (e != ESP_OK)
        return e;
    uint64_t observed = esp_timer_get_time();
    overflow = ptr[1] & 31;
    unsigned count = (ptr[0] - ptr[2]) & 31;
    // Equal pointers can mean full after 32 unread pairs. Conservatively reset
    // on any overflow rather than emit samples with ambiguous FIFO/timestamps.
    if (overflow) {
        for (uint8_t reg = 4; reg <= 6; reg++) {
            e = write(ppg, reg, 0);
            if (e != ESP_OK)
                return e;
        }
        last_ppg = 0;
        return ESP_OK;
    }
    if (!count)
        return ESP_OK;
    uint64_t first = last_ppg ? last_ppg + 10000 : observed - (count - 1) * 10000;
    // A reconstructed timestamp must never run ahead of its observation.
    if (first + (count - 1) * 10000 > observed)
        first = observed - (count - 1) * 10000;
    if (last_ppg && first <= last_ppg)
        return ESP_ERR_INVALID_STATE;
    for (unsigned i = 0; i < count; i++) {
        uint8_t b[6];
        e = read(ppg, 7, b, 6);
        if (e != ESP_OK)
            return e;
        raw::Record r = {};
        r.kind = raw::Record::PPG;
        r.ppg = {first + i * 10000, raw::decode18(b), raw::decode18(b + 3)};
        emit(r);
        last_ppg = r.ppg.t_us;
    }
    return ESP_OK;
}
} // namespace sensors
