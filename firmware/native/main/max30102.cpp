#include "i2c_bus.hpp"
#include "esp_timer.h"
#include "freertos/FreeRTOS.h"
#include "freertos/task.h"
#include <atomic>
namespace sensors {
static uint64_t last_ppg;
static std::atomic<const char *> debug_reason{"not initialized"};
static std::atomic<uint32_t> timestamp_adjustments{0}, timestamp_deferrals{0};
const char *ppg_debug_reason() { return debug_reason.load(); }
uint32_t ppg_timestamp_adjustments() { return timestamp_adjustments.load(); }
uint32_t ppg_timestamp_deferrals() { return timestamp_deferrals.load(); }
esp_err_t ppg_init() {
    debug_reason = "initializing";
    uint8_t id;
    auto e = read(ppg, 0xff, &id, 1);
    if (e != ESP_OK) {
        debug_reason = "I2C part-ID read failed";
        return e;
    }
    // Shared by MAX3010x models: compatibility check, not unique model identification.
    if (id != 0x15) {
        debug_reason = "incompatible part-ID";
        return ESP_ERR_NOT_FOUND;
    }
    e = write(ppg, 0x09, 0x40);
    if (e != ESP_OK) {
        debug_reason = "I2C reset write failed";
        return e;
    }
    vTaskDelay(pdMS_TO_TICKS(10));
    uint8_t mode;
    e = read(ppg, 0x09, &mode, 1);
    if (e != ESP_OK) {
        debug_reason = "I2C reset read failed";
        return e;
    }
    if (mode & 0x40) {
        debug_reason = "sensor reset did not finish";
        return ESP_ERR_INVALID_STATE;
    }
    // FIFO averaging=1, rollover disabled: overflow counter reports rejected pairs.
    // 0x27: 4096 nA range, 100 red/IR pairs/s, 411 us pulses (18-bit).
    // MAX30102 has two LED channels; 0x0e is reserved and must not be written.
    const uint8_t settings[][2] = {{0x08, 0x00}, {0x0a, 0x27}, {0x0c, 0x1f}, {0x0d, 0x1f},
                                  {0x04, 0},    {0x05, 0},    {0x06, 0},    {0x09, 0x03}};
    for (auto &s : settings) {
        e = write(ppg, s[0], s[1]);
        if (e != ESP_OK) {
            debug_reason = "I2C configuration write failed";
            return e;
        }
    }
    last_ppg = 0;
    debug_reason = "none";
    return ESP_OK;
}
esp_err_t ppg_drain(void (*emit)(const raw::Record &), uint8_t &overflow) {
    uint8_t ptr[3];
    overflow = 0;
    auto e = read(ppg, 0x04, ptr, 3);
    if (e != ESP_OK) {
        debug_reason = "I2C FIFO-pointer read failed";
        return e;
    }
    uint64_t observed = esp_timer_get_time();
    overflow = ptr[1] & 31;
    unsigned count = (ptr[0] - ptr[2]) & 31;
    // Equal pointers can mean full after 32 unread pairs. Conservatively reset
    // on any overflow rather than emit samples with ambiguous FIFO/timestamps.
    if (overflow) {
        for (uint8_t reg = 4; reg <= 6; reg++) {
            e = write(ppg, reg, 0);
            if (e != ESP_OK) {
                debug_reason = "I2C overflow recovery failed";
                return e;
            }
        }
        last_ppg = 0;
        return ESP_OK;
    }
    if (!count)
        return ESP_OK;
    // The sensor oscillator and host polling do not share a clock. Preserve FIFO
    // pairs instead of restarting the sensor when nominal 10ms steps do not fit.
    // If even one microsecond per pair cannot fit, leave the FIFO unread until
    // the next poll. Never fabricate duplicate, backward, or future timestamps.
    if (observed < count || (last_ppg && (observed <= last_ppg || observed - last_ppg < count))) {
        ++timestamp_deferrals;
        debug_reason = "waiting for timestamp room; FIFO unread";
        return ESP_OK;
    }
    uint64_t timestamps[31];
    constexpr uint64_t nominal_period = 10000;
    if (!last_ppg || observed - last_ppg > (count + 1) * nominal_period) {
        // Initial anchoring or a long silence: put the newest pair at observation
        // time. Long gaps remain visible to downstream continuity checks.
        uint64_t period = observed / count < nominal_period ? observed / count : nominal_period;
        uint64_t first = observed - (count - 1) * period;
        for (unsigned i = 0; i < count; ++i)
            timestamps[i] = first + i * period;
        if (last_ppg)
            ++timestamp_adjustments;
    } else if (observed - last_ppg < count * nominal_period) {
        // Fit this drain into (previous timestamp, observation]. Division first
        // avoids overflow for long-running 64-bit acquisition clocks.
        uint64_t span = observed - last_ppg;
        for (unsigned i = 0; i < count; ++i)
            timestamps[i] = last_ppg + (span / count) * (i + 1) + ((span % count) * (i + 1)) / count;
        ++timestamp_adjustments;
    } else {
        for (unsigned i = 0; i < count; ++i)
            timestamps[i] = last_ppg + (i + 1) * nominal_period;
    }
    debug_reason = "none";
    for (unsigned i = 0; i < count; i++) {
        uint8_t b[6];
        e = read(ppg, 7, b, 6);
        if (e != ESP_OK) {
            debug_reason = "I2C FIFO-data read failed";
            return e;
        }
        raw::Record r = {};
        r.kind = raw::Record::PPG;
        r.ppg = {timestamps[i], raw::decode18(b), raw::decode18(b + 3)};
        emit(r);
        last_ppg = r.ppg.t_us;
    }
    return ESP_OK;
}
} // namespace sensors
