#include "raw.hpp"
#include <cassert>
#include <cstdio>
#include <cstring>
int main() {
    uint64_t deadline = 2000;
    assert(raw::advance_deadline(2100, deadline) == 0 && deadline == 4000);
    assert(raw::advance_deadline(14500, deadline) == 5 && deadline == 16000);
    assert(raw::advance_deadline(16000, deadline) == 0 && deadline == 18000);
    uint8_t negative[] = {0xff, 0x80}, positive[] = {0x24, 0x80};
    assert(raw::decode_temperature(negative) == -128);
    assert(raw::decode_temperature(positive) == 9344);
    uint8_t pair[] = {0x01, 0x23, 0x45, 0x02, 0x67, 0x89};
    assert(raw::decode18(pair) == 0x12345 && raw::decode18(pair + 3) == 0x26789);
    raw::Ring<raw::Batch, 10> queue;
    raw::Batch b = {};
    b.end_us = UINT64_C(5000000000);
    b.count = 3;
    b.records[0].kind = raw::Record::ECG;
    b.records[0].ecg = {b.end_us - 2000, 3210, true, false};
    b.records[1].kind = raw::Record::PPG;
    b.records[1].ppg = {b.end_us - 1000, raw::decode18(pair), raw::decode18(pair + 3)};
    b.records[2].kind = raw::Record::TEMP;
    b.records[2].temp = {b.end_us, -128};
    unsigned drops = 0;
    for (unsigned i = 0; i < 15; i++) {
        b.sequence = i;
        drops += queue.push(b);
    }
    assert(drops == 5);
    for (unsigned i = 5; i < 15; i++) {
        assert(queue.pop(b) && b.sequence == i);
    }
    raw::Batch unused;
    assert(!queue.pop(unused));
    char json[12288];
    size_t n = raw::serialize(b, "0123456789abcdef0123456789abcdef", json, sizeof(json));
    assert(n > 0);
    char exact[12288];
    assert(raw::serialize(b, "0123456789abcdef0123456789abcdef", exact, n) == 0);
    assert(raw::serialize(b, "0123456789abcdef0123456789abcdef", exact, n + 1) == n);
    // Queue records before preceding frames are discarded. Final diagnostics
    // must reflect those losses, while acquisition/ring state stays at dequeue.
    raw::Diagnostics queued = b.diagnostics;
    queued.ecg_errors = 7;
    queued.dropped_output_batches = 5;
    size_t prefix =
        raw::serialize_prefix(b, "0123456789abcdef0123456789abcdef", exact, sizeof(exact));
    assert(prefix > 0);
    uint32_t stale = 0;
    for (uint64_t end_us : {UINT64_C(1000000), UINT64_C(1020000)}) {
        assert(raw::publication(1500000, end_us, true, 1, 1) == raw::PublishDecision::stale);
        ++stale;
    }
    assert(raw::publication(1500000, 1400000, true, 1, 1) == raw::PublishDecision::publish);
    queued.mqtt_connected = true;
    queued.mqtt_stale_discards = stale;
    queued.mqtt_disconnected_discards = 3;
    queued.mqtt_publish_failures = 1;
    size_t finalized = raw::finish_serialization(queued, exact, sizeof(exact), prefix);
    assert(finalized > prefix);
    assert(strstr(exact, "\"mqtt_stale_discards\":2"));
    assert(strstr(exact, "\"mqtt_disconnected_discards\":3"));
    assert(strstr(exact, "\"mqtt_publish_failures\":1"));
    assert(strstr(exact, "\"mqtt_connected\":true"));
    assert(strstr(exact, "\"ecg_errors\":7"));
    assert(strstr(exact, "\"dropped_output_batches\":5"));
    raw::Batch expected = b;
    expected.diagnostics = queued;
    char complete[12288];
    assert(raw::serialize(expected, "0123456789abcdef0123456789abcdef", complete,
                          sizeof(complete)) == finalized);
    assert(strcmp(exact, complete) == 0);
    assert(raw::finish_serialization(queued, exact, finalized, prefix) == 0);
    assert(raw::finish_serialization(queued, exact, finalized + 1, prefix) == finalized);
    assert(raw::finish_serialization(queued, exact, sizeof(exact), 0) == 0);
    assert(raw::finish_serialization(queued, exact, prefix, prefix) == 0);
    assert(strstr(json, "\"raw\":-128"));
    assert(strstr(json, "\"estimated\":true"));
    assert(strstr(json, "\"adc\":3210,\"leads_off\":1"));
    assert(strstr(json, "\"wifi_enabled\":false,\"wifi_connected\":false"));
    puts(json);
    b.diagnostics.wifi_enabled = true;
    b.diagnostics.wifi_connected = true;
    b.diagnostics.wifi_disconnects = UINT32_MAX;
    b.diagnostics.wifi_reason = 201;
    b.diagnostics.wifi_error = 257;
    assert(raw::serialize(b, "0123456789abcdef0123456789abcdef", exact, sizeof(exact)) > 0);
    assert(strstr(exact, "\"wifi_enabled\":true,\"wifi_connected\":true"));
    assert(strstr(exact, "\"wifi_disconnects\":4294967295,\"wifi_reason\":201,\"wifi_error\":257"));
    raw::Batch flags = {};
    flags.count = 1;
    flags.records[0].kind = raw::Record::ECG;
    const bool plus[] = {false, true, false, true};
    const bool minus[] = {false, false, true, true};
    for (unsigned i = 0; i < 4; i++) {
        flags.records[0].ecg = {100, 3210, plus[i], minus[i]};
        assert(raw::serialize(flags, "0123456789abcdef0123456789abcdef", exact, sizeof(exact)) > 0);
        char expected[32];
        snprintf(expected, sizeof(expected), "\"leads_off\":%u", i);
        assert(strstr(exact, expected) && strstr(exact, "\"adc\":3210"));
    }
    assert(raw::publication(200000, 0, true, 1, 1) == raw::PublishDecision::publish);
    assert(raw::publication(200001, 0, true, 1, 1) == raw::PublishDecision::stale);
    assert(raw::publication(1, 2, true, 1, 1) == raw::PublishDecision::publish);
    assert(raw::publication(100, 100, false, 1, 1) == raw::PublishDecision::disconnected);
    assert(raw::publication(100, 100, true, 1, 2) == raw::PublishDecision::disconnected);
    assert(strstr(json, "mqtt_disconnected_discards"));
    assert(!strstr(json, "serial_"));
    // A blocked output consumer cannot grow the ring beyond ten batches.
    for (unsigned i = 0; i < 250; i++) {
        b.sequence = i;
        queue.push(b);
    }
    assert(queue.clear() == 10);
    assert(!queue.pop(unused));
    char tiny[8];
    assert(raw::serialize(b, "test", tiny, sizeof(tiny)) == 0);
    b.count = raw::capacity;
    for (auto &r : b.records) {
        r.kind = raw::Record::ECG;
        r.ecg = {UINT64_MAX, 4095, true, true};
    }
    assert(raw::serialize(b, "0123456789abcdef0123456789abcdef", json, sizeof(json)) > 0);
}
