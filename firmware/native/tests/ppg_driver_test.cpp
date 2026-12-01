#include "i2c_bus.hpp"
#include "freertos/FreeRTOS.h"
#include <cassert>
#include <utility>
#include <vector>

// Link max30102.cpp unchanged against a mocked I2C bus and ESP-IDF runtime.
namespace {
using Setting = std::pair<uint8_t, uint8_t>;
const std::vector<Setting> expected = {
    {0x09, 0x40}, // Reset before configuration.
    {0x08, 0x00}, // No averaging or rollover.
    {0x0a, 0x27}, // 4096 nA, 100 Hz, 411 us / 18 bits.
    {0x0c, 0x1f}, {0x0d, 0x1f}, // Red and IR amplitudes only.
    {0x04, 0x00}, {0x05, 0x00}, {0x06, 0x00}, // Empty FIFO.
    {0x09, 0x03}, // SpO2 mode acquires paired red/IR samples.
};
std::vector<Setting> writes;
uint8_t part_id;
bool reset_stuck;
unsigned transactions, fail_at, delays;
void setup() {
    writes.clear();
    part_id = 0x15;
    reset_stuck = false;
    transactions = fail_at = delays = 0;
}
bool fail() { return ++transactions == fail_at; }
} // namespace

namespace sensors {
i2c_master_dev_handle_t ppg = reinterpret_cast<void *>(0x57), temp = nullptr;
esp_err_t read(i2c_master_dev_handle_t dev, uint8_t reg, uint8_t *bytes, size_t count) {
    assert(dev == ppg && count == 1);
    if (fail())
        return ESP_FAIL;
    if (reg == 0xff) {
        assert(writes.empty());
        *bytes = part_id;
    } else {
        assert(reg == 0x09 && delays == 1);
        assert(writes.size() == 1 && writes[0] == expected[0]);
        *bytes = reset_stuck ? 0x40 : 0;
    }
    return ESP_OK;
}
esp_err_t write(i2c_master_dev_handle_t dev, uint8_t reg, uint8_t value) {
    assert(dev == ppg);
    // An unexpected/reserved write fails immediately, even if the value is zero.
    assert(writes.size() < expected.size());
    assert(Setting(reg, value) == expected[writes.size()]);
    if (fail())
        return ESP_FAIL;
    writes.emplace_back(reg, value);
    return ESP_OK;
}
} // namespace sensors

int64_t esp_timer_get_time() { return 1000000; }
void vTaskDelay(TickType_t ticks) {
    assert(ticks == pdMS_TO_TICKS(10));
    ++delays;
}

int main() {
    setup();
    assert(sensors::ppg_init() == ESP_OK);
    assert(writes == expected && delays == 1);
    const unsigned init_transactions = transactions;

    for (uint8_t id : {0x00, 0x11, 0x14, 0x16, 0xff}) {
        setup();
        part_id = id;
        assert(sensors::ppg_init() == ESP_ERR_NOT_FOUND);
        assert(writes.empty() && delays == 0 && transactions == 1);
    }
    setup();
    reset_stuck = true;
    assert(sensors::ppg_init() == ESP_ERR_INVALID_STATE);
    assert(writes.size() == 1 && transactions == 3);

    // Fail every transaction in turn: ID read, reset write/read, and all settings.
    // No subsequent writes may follow a failure. A retry must configure normally.
    for (unsigned i = 1; i <= init_transactions; ++i) {
        setup();
        fail_at = i;
        const auto error = sensors::ppg_init();
        assert(error == (i == 3 ? ESP_ERR_INVALID_STATE : ESP_FAIL));
        assert(transactions == i);
        const unsigned completed_writes = i <= 2 ? 0 : (i == 3 ? 1 : i - 3);
        assert(writes.size() == completed_writes);
        setup();
        assert(sensors::ppg_init() == ESP_OK);
        assert(writes == expected);
    }
}
