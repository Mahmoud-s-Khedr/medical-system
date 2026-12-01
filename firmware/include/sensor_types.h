#pragma once
#include <stdint.h>
#include "config.h"

struct VitalsData {
    // MAX30205 (Body Temperature)
    float bodyTempC;
    bool  tempValid;

    // MAX30101 (Pulse Oximeter & Heart Rate)
    float    heartRateBpm;
    float    spo2Percent;
    uint32_t irRaw;
    uint32_t redRaw;
    bool     fingerDetected;

    // AD8232 (Single-Lead ECG — batched @ ECG_SAMPLE_RATE_HZ)
    int      ecgRaw;
    int16_t  ecgSamples[ECG_BATCH_SIZE];
    uint8_t  ecgSampleCount;
    bool     ecgLeadsOff;

    // Metadata
    uint32_t seq;
    uint32_t timestampMs;
    bool     simulated;
};
