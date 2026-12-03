#include "i2c_bus.hpp"
#include "freertos/FreeRTOS.h"
#include <cassert>
#include <cstring>
#include <limits>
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
bool draining;
int64_t timer_us;
esp_err_t failed_read;
uint8_t fifo_count, overflow_count;
std::vector<raw::Record> emitted;
unsigned transactions, fail_at, delays;
void setup() {
    writes.clear();
    part_id = 0x15;
    reset_stuck = false;
    draining = false;
    timer_us = 1000000;
    failed_read = ESP_FAIL;
    fifo_count = 1;
    overflow_count = 0;
    emitted.clear();
    transactions = fail_at = delays = 0;
}
bool fail() { return ++transactions == fail_at; }
} // namespace

namespace sensors {
i2c_master_dev_handle_t ppg = reinterpret_cast<void *>(0x57), temp = nullptr;
esp_err_t read(i2c_master_dev_handle_t dev, uint8_t reg, uint8_t *bytes, size_t count) {
    assert(dev == ppg);
    if (fail())
        return failed_read;
    if (draining) {
        if (reg == 0x04) {
            assert(count == 3);
            bytes[0] = fifo_count; bytes[1] = overflow_count; bytes[2] = 0;
        } else {
            assert(reg == 0x07 && count == 6);
            for (size_t i = 0; i < count; ++i) bytes[i] = 1;
            --fifo_count;
        }
        return ESP_OK;
    }
    assert(count == 1);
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
    if (draining) {
        assert(reg >= 4 && reg <= 6 && value == 0);
        if (reg == 5) overflow_count = 0;
        if (reg == 6) fifo_count = 0;
        writes.emplace_back(reg, value);
        return ESP_OK;
    }
    // An unexpected/reserved write fails immediately, even if the value is zero.
    assert(writes.size() < expected.size());
    assert(Setting(reg, value) == expected[writes.size()]);
    if (fail())
        return ESP_FAIL;
    writes.emplace_back(reg, value);
    return ESP_OK;
}
} // namespace sensors

int64_t esp_timer_get_time() { return timer_us; }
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
        assert(error == ESP_FAIL); // Preserve the underlying bus error, including reset reads.
        assert(transactions == i);
        const unsigned completed_writes = i <= 2 ? 0 : (i == 3 ? 1 : i - 3);
        assert(writes.size() == completed_writes);
        setup();
        assert(sensors::ppg_init() == ESP_OK);
        assert(writes == expected);
    }

    // An observation with no timestamp room defers without touching FIFO data.
    setup();
    assert(sensors::ppg_init() == ESP_OK);
    draining = true;
    auto collect = [](const raw::Record &r) { emitted.push_back(r); };
    uint8_t overflow;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.size() == 1 && emitted[0].ppg.t_us == 1000000);
    fifo_count = 1;
    auto deferrals = sensors::ppg_timestamp_deferrals();
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.size() == 1);
    assert(fifo_count == 1 && sensors::ppg_timestamp_deferrals() == deferrals + 1);
    timer_us += 5000;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.size() == 2 && emitted.back().ppg.t_us == uint64_t(timer_us));

    // A faster sensor clock must not trigger two-second acquisition restarts.
    // Every acquired FIFO pair is preserved, ordered, and bounded by observation.
    setup();
    assert(sensors::ppg_init() == ESP_OK);
    draining = true;
    for (unsigned i = 0; i < 1000; ++i) {
        timer_us += 9615; // Approximately 104 pairs/s, observed on the real board.
        fifo_count = 1;
        assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
        assert(fifo_count == 0);
        assert(emitted.back().ppg.t_us <= uint64_t(timer_us));
        if (i) assert(emitted[i].ppg.t_us > emitted[i - 1].ppg.t_us);
    }
    assert(emitted.size() == 1000 && writes == expected);

    // Two pairs arriving within one nominal period need bounded interpolation.
    timer_us += 10000;
    auto previous = emitted.back().ppg.t_us;
    fifo_count = 2;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.size() == 1002);
    assert(emitted[1000].ppg.t_us > previous);
    assert(emitted[1001].ppg.t_us > emitted[1000].ppg.t_us);
    assert(emitted.back().ppg.t_us <= uint64_t(timer_us));

    // A real long silence stays visible instead of being timestamped as 10ms.
    previous = emitted.back().ppg.t_us;
    timer_us += 1000000;
    fifo_count = 1;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.back().ppg.t_us - previous >= 1000000);

    // Overflow still reports loss and resets FIFO; it is not masked by retiming.
    auto before = emitted.size();
    fifo_count = 31; overflow_count = 2;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK && overflow == 2);
    assert(emitted.size() == before && fifo_count == 0);
    timer_us += 20000;
    fifo_count = 2;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.size() == before + 2 && emitted.back().ppg.t_us <= uint64_t(timer_us));

    // Early boot cannot underflow, and long-running clocks cannot overflow.
    setup();
    assert(sensors::ppg_init() == ESP_OK);
    draining = true;
    timer_us = 1; fifo_count = 3;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.empty() && fifo_count == 3);
    timer_us = 30000;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted.size() == 3 && emitted.front().ppg.t_us > 0);
    timer_us = std::numeric_limits<int64_t>::max() - 10000;
    fifo_count = 31;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    previous = emitted.back().ppg.t_us;
    timer_us += 5000; fifo_count = 3;
    assert(sensors::ppg_drain(collect, overflow) == ESP_OK);
    assert(emitted[emitted.size() - 3].ppg.t_us > previous);
    assert(emitted.back().ppg.t_us <= uint64_t(timer_us));

    // Actual bus failures still propagate without emitting a sample.
    setup();
    assert(sensors::ppg_init() == ESP_OK);
    draining = true;
    failed_read = ESP_ERR_INVALID_STATE;
    fail_at = transactions + 1;
    assert(sensors::ppg_drain(collect, overflow) == ESP_ERR_INVALID_STATE);
    assert(emitted.empty());
    assert(std::strstr(sensors::ppg_debug_reason(), "I2C FIFO-pointer"));
}
