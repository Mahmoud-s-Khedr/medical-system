#pragma once
#include <cstddef>
#include <cstdint>
#include <array>
namespace raw {
constexpr size_t capacity = 64;
struct Ecg {
    uint64_t t_us;
    uint16_t adc;
    bool lo_plus, lo_minus;
};
struct Ppg {
    uint64_t t_us;
    uint32_t red, ir;
}; // Always estimated, FIFO order + 10ms
struct Temperature {
    uint64_t t_us;
    int16_t raw;
}; // signed, 1/256 C per LSB
struct Record {
    enum Kind : uint8_t { ECG, PPG, TEMP } kind;
    union {
        Ecg ecg;
        Ppg ppg;
        Temperature temp;
    };
};
struct Diagnostics {
    uint32_t ecg_errors, ppg_errors, temp_errors, missed_ecg_deadlines;
    uint32_t fifo_overflow_events, ppg_lost_at_least, unknown_loss_events;
    uint32_t record_drops, dropped_output_batches;
    uint32_t serial_serialize_max_us, serial_write_max_us;
    bool ecg_available, ppg_available, temp_available;
    bool wifi_enabled = false, wifi_connected = false;
    uint32_t wifi_disconnects = 0, wifi_reason = 0, wifi_error = 0;
};
struct Batch {
    uint64_t sequence, end_us;
    size_t count;
    std::array<Record, capacity> records;
    Diagnostics diagnostics;
};
// Caller supplies synchronization; push drops the oldest element when full.
template <typename T, size_t N> class Ring {
    std::array<T, N> items{};
    size_t head = 0, size_ = 0;

  public:
    bool push(const T &value) {
        bool dropped = size_ == N;
        if (dropped) {
            head = (head + 1) % N;
            --size_;
        }
        items[(head + size_) % N] = value;
        ++size_;
        return dropped;
    }
    bool pop(T &value) {
        if (!size_)
            return false;
        value = items[head];
        head = (head + 1) % N;
        --size_;
        return true;
    }
};
// Advance to the next future slot; return skipped deadlines, never catch up.
inline uint64_t advance_deadline(uint64_t now, uint64_t &deadline) {
    const uint64_t missed = (now - deadline) / 2000;
    deadline += (missed + 1) * 2000;
    return missed;
}
uint32_t decode18(const uint8_t *bytes);
int16_t decode_temperature(const uint8_t *bytes);
// Returns zero on insufficient space. Never returns truncated JSON.
size_t serialize(const Batch &, const char *session, char *output, size_t size);
} // namespace raw
