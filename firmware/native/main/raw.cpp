#include "raw.hpp"
#include <charconv>
#include <cstring>
namespace raw {
uint32_t decode18(const uint8_t *b) {
    return ((uint32_t(b[0]) << 16) | (uint32_t(b[1]) << 8) | b[2]) & 0x3ffff;
}
int16_t decode_temperature(const uint8_t *b) {
    return static_cast<int16_t>((uint16_t(b[0]) << 8) | b[1]);
}
namespace {
// No heap allocation or printf formatting in the output path. Reserve one byte
// for the terminator, and fail the complete batch rather than truncate JSON.
class Writer {
    char *out;
    size_t size, pos = 0;
    bool valid = true;

  public:
    Writer(char *output, size_t capacity, size_t offset = 0)
        : out(output), size(capacity), pos(offset), valid(offset < capacity) {}
    void text(const char *s) {
        if (!valid)
            return;
        size_t n = strlen(s);
        if (n >= size - pos) {
            valid = false;
            return;
        }
        memcpy(out + pos, s, n);
        pos += n;
    }
    template <class T> void number(T value) {
        if (!valid)
            return;
        auto result = std::to_chars(out + pos, out + size - 1, value);
        if (result.ec != std::errc{}) {
            valid = false;
            return;
        }
        pos = result.ptr - out;
    }
    void boolean(bool value) {
        text(value ? "true" : "false");
    }
    void key(const char *name) {
        text("\"");
        text(name);
        text("\":");
    }
    template <class T> void counter(const char *name, T value) {
        key(name);
        number(value);
        text(",");
    }
    size_t finish() {
        if (!valid)
            return 0;
        out[pos] = '\0';
        return pos;
    }
};
} // namespace
size_t serialize_prefix(const Batch &b, const char *session, char *out, size_t size) {
    if (b.count > capacity || size == 0)
        return 0;
    Writer w(out, size);
    w.text("{\"schema_version\":1,\"session_id\":\"");
    w.text(session);
    w.text("\",");
    w.counter("sequence", b.sequence);
    w.counter("end_us", b.end_us);
    w.text("\"config\":{\"ecg_hz\":500,\"adc_bits\":12,\"adc_atten_db\":12,\"ppg_hz\":100,\"fifo_"
           "averaging\":1,\"pulse_width_us\":411,\"range_na\":4096,\"red_led\":31,\"ir_led\":31,"
           "\"temperature_hz\":1,\"temperature_lsb_c\":0.00390625,\"batch_period_us\":20000},"
           "\"records\":[");
    for (size_t i = 0; i < b.count; i++) {
        const auto &r = b.records[i];
        if (i)
            w.text(",");
        if (r.kind == Record::ECG) {
            w.text("{\"type\":\"ecg\",");
            w.counter("t_us", r.ecg.t_us);
            w.counter("adc", r.ecg.adc);
            w.key("leads_off");
            // Lossless GPIO bit packing keeps 500Hz output compact.
            w.number(unsigned(r.ecg.lo_plus) | (unsigned(r.ecg.lo_minus) << 1));
            w.text("}");
        } else if (r.kind == Record::PPG) {
            w.text("{\"type\":\"ppg\",");
            w.counter("t_us", r.ppg.t_us);
            w.counter("red", r.ppg.red);
            w.counter("ir", r.ppg.ir);
            w.text("\"estimated\":true}");
        } else {
            w.text("{\"type\":\"temperature\",");
            w.counter("t_us", r.temp.t_us);
            w.key("raw");
            w.number(r.temp.raw);
            w.text("}");
        }
    }
    w.text("],\"diagnostics\":{");
    return w.finish();
}
size_t finish_serialization(const Diagnostics &d, char *out, size_t size, size_t prefix_size) {
    if (!prefix_size || prefix_size >= size)
        return 0;
    Writer w(out, size, prefix_size);
    w.counter("ecg_errors", d.ecg_errors);
    w.counter("ppg_errors", d.ppg_errors);
    w.counter("temp_errors", d.temp_errors);
    w.counter("missed_ecg_deadlines", d.missed_ecg_deadlines);
    w.counter("fifo_overflow_events", d.fifo_overflow_events);
    w.counter("ppg_lost_at_least", d.ppg_lost_at_least);
    w.counter("unknown_loss_events", d.unknown_loss_events);
    w.counter("record_drops", d.record_drops);
    w.counter("dropped_output_batches", d.dropped_output_batches);
    w.counter("mqtt_disconnected_discards", d.mqtt_disconnected_discards);
    w.counter("mqtt_stale_discards", d.mqtt_stale_discards);
    w.counter("mqtt_publish_failures", d.mqtt_publish_failures);
    w.key("mqtt_connected");
    w.boolean(d.mqtt_connected);
    w.text(",");
    w.key("ecg_available");
    w.boolean(d.ecg_available);
    w.text(",");
    w.key("ppg_available");
    w.boolean(d.ppg_available);
    w.text(",");
    w.key("temp_available");
    w.boolean(d.temp_available);
    w.text(",");
    w.key("wifi_enabled");
    w.boolean(d.wifi_enabled);
    w.text(",");
    w.key("wifi_connected");
    w.boolean(d.wifi_connected);
    w.text(",");
    w.counter("wifi_disconnects", d.wifi_disconnects);
    w.counter("wifi_reason", d.wifi_reason);
    w.key("wifi_error");
    w.number(d.wifi_error);
    w.text("}}\n");
    return w.finish();
}
size_t serialize(const Batch &b, const char *session, char *out, size_t size) {
    return finish_serialization(b.diagnostics, out, size, serialize_prefix(b, session, out, size));
}
} // namespace raw
