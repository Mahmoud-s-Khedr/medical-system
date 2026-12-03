#include "sensor_debug.hpp"
#include "runtime.hpp"
#include "i2c_bus.hpp"
#include "esp_timer.h"
#include <cstdio>
#include <inttypes.h>

namespace acquisition {
namespace {
struct Channel {
    raw::Record latest{};
    uint32_t samples = 0;
    bool seen = false;
    esp_err_t error = ESP_OK;
    const char *operation = "starting";
};
Channel channels[3];
portMUX_TYPE lock = portMUX_INITIALIZER_UNLOCKED;
}

void debug_sensor_record(const raw::Record &record) {
    portENTER_CRITICAL(&lock);
    auto &channel = channels[record.kind];
    channel.latest = record;
    ++channel.samples;
    channel.seen = true;
    channel.error = ESP_OK;
    channel.operation = "read";
    portEXIT_CRITICAL(&lock);
}

void debug_sensor_error(raw::Record::Kind kind, esp_err_t error, const char *operation) {
    portENTER_CRITICAL(&lock);
    channels[kind].error = error;
    channels[kind].operation = operation;
    portEXIT_CRITICAL(&lock);
}

void sensor_debug_task(void *) {
    printf("[Sensors] Reporting once per second. I2C SDA=8 SCL=9; MAX30102=0x57 MAX30205=0x%02x.\n", sensors::temperature_i2c_address);
    printf("[Sensors] AD8232 OUT=GPIO4 LO+=GPIO5 LO-=GPIO6. ADC availability does not confirm electrode contact.\n");
    TickType_t wake = xTaskGetTickCount();
    uint64_t previous = esp_timer_get_time();
    const char *names[] = {"AD8232", "MAX30102", "MAX30205"};
    bool scan_reported = false;
    while (true) {
        vTaskDelayUntil(&wake, pdMS_TO_TICKS(1000));
        uint64_t now = esp_timer_get_time();
        auto bus = sensors::i2c_debug_snapshot();
        if (bus.scanned && !scan_reported) {
            char addresses[600] = {};
            size_t used = 0;
            for (unsigned address = 0x08; address <= 0x77; ++address) {
                if (bus.found[address / 32] & (uint32_t(1) << (address % 32)))
                    used += snprintf(addresses + used, sizeof(addresses) - used, "0x%02x ", address);
            }
            printf("[I2C scan] SDA=GPIO8 SCL=GPIO9 startup_idle_levels=%d/%d probe_speed=100kHz ACK_addresses=%s timeouts=%lu other_errors=%lu\n",
                   bus.idle_sda, bus.idle_scl, used ? addresses : "NONE",
                   static_cast<unsigned long>(bus.timeouts), static_cast<unsigned long>(bus.other_errors));
            printf("[I2C scan] Address ACK does not identify the chip. Expected MAX30102=0x57 MAX30205=0x%02x; acquisition stays at 400kHz.\n", sensors::temperature_i2c_address);
            scan_reported = true;
        }
        Channel snapshot[3];
        portENTER_CRITICAL(&lock);
        for (size_t i = 0; i < 3; ++i) {
            snapshot[i] = channels[i];
            channels[i].samples = 0;
        }
        portEXIT_CRITICAL(&lock);
        bool available[] = {diag.ecg.load(), diag.ppg.load(), diag.temp.load()};
        uint32_t errors[] = {diag.ecg_errors.load(), diag.ppg_errors.load(), diag.temp_errors.load()};
        for (size_t i = 0; i < 3; ++i) {
            const auto &s = snapshot[i];
            char values[112], age[24];
            uint64_t timestamp = 0;
            if (!s.seen) {
                snprintf(values, sizeof(values), "no successful reading yet");
                snprintf(age, sizeof(age), "--");
            } else {
                if (i == raw::Record::ECG) {
                    const auto &v = s.latest.ecg;
                    timestamp = v.t_us;
                    snprintf(values, sizeof(values), "adc=%u LO+=%d LO-=%d", v.adc, v.lo_plus, v.lo_minus);
                } else if (i == raw::Record::PPG) {
                    const auto &v = s.latest.ppg;
                    timestamp = v.t_us;
                    snprintf(values, sizeof(values), "red=%lu ir=%lu", static_cast<unsigned long>(v.red), static_cast<unsigned long>(v.ir));
                } else {
                    const auto &v = s.latest.temp;
                    timestamp = v.t_us;
                    snprintf(values, sizeof(values), "raw=%d temperature=%.2f C", v.raw, static_cast<double>(v.raw) / 256.0);
                }
                snprintf(age, sizeof(age), "%" PRIu64, now >= timestamp ? (now - timestamp) / 1000 : 0);
            }
            printf("[%s] %s samples=%lu/%" PRIu64 "ms age_ms=%s available=%d errors=%lu last_error=%s (0x%x) stage=%s\n",
                   names[i], values, static_cast<unsigned long>(s.samples), (now - previous) / 1000,
                   age, available[i], static_cast<unsigned long>(errors[i]), esp_err_to_name(s.error),
                   static_cast<unsigned>(s.error), s.operation);
        }
        const char *probe = !bus.temperature_probed ? "not tested" :
            bus.temperature_probe == ESP_OK ? "ACK" :
            bus.temperature_probe == ESP_ERR_NOT_FOUND ? "NO_ACK" : esp_err_to_name(bus.temperature_probe);
        printf("[I2C detail] PPG_reason=%s retimings=%lu deferrals=%lu; PPG_bus_failures=%lu last_failed=%s reg=0x%02x error=%s; TEMP_probe_0x%02x=%s bus_failures=%lu last_failed=%s reg=0x%02x error=%s\n",
               sensors::ppg_debug_reason(), static_cast<unsigned long>(sensors::ppg_timestamp_adjustments()),
               static_cast<unsigned long>(sensors::ppg_timestamp_deferrals()), static_cast<unsigned long>(bus.ppg.failures),
               bus.ppg.failures ? (bus.ppg.writing ? "write" : "read") : "none", bus.ppg.reg, esp_err_to_name(bus.ppg.error),
               sensors::temperature_i2c_address, probe, static_cast<unsigned long>(bus.temperature.failures),
               bus.temperature.failures ? (bus.temperature.writing ? "write" : "read") : "none", bus.temperature.reg, esp_err_to_name(bus.temperature.error));
        previous = now;
    }
}
}
