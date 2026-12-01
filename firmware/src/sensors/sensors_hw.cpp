#include <Arduino.h>
#include <Wire.h>
#include <MAX30105.h>
#include <heartRate.h>
#include "config.h"
#include "sensors.h"

// ============================================================================
// Unified Hardware Sensor Implementation (compiled for BOTH esp32s3_sim & esp32s3_hw)
//   - MAX30205 : I2C Body Temperature (0x48)
//   - MAX30101 : I2C Pulse Oximeter & Heart Rate (0x57)
//   - AD8232   : Analog ECG (GPIO 4 / ADC1_CH3) + LO+ (GPIO 5) + LO- (GPIO 6)
// ============================================================================

namespace Sensors {

static MAX30105 max30101;
static bool hasMax30205 = false;
static bool hasMax30101 = false;

// Rolling average for MAX30101 BPM (tracks actual count to avoid startup zero-bias)
static const uint8_t RATE_SIZE = 4;
static uint8_t rates[RATE_SIZE] = {0};
static uint8_t rateSpot = 0;
static uint8_t rateCount = 0;
static uint32_t lastBeatMs = 0;
static bool hasLastBeat = false;
static float currentBpm = 0.0f;

// Batching state
static VitalsData working = {};
static uint8_t tickCounter = 0;
static uint32_t packetSeq = 0;

static void scanI2CBus() {
    Serial.println("[I2C] Scanning bus...");
    uint8_t found = 0;
    for (uint8_t addr = 1; addr < 127; addr++) {
        Wire.beginTransmission(addr);
        if (Wire.endTransmission() == 0) {
            Serial.printf("[I2C] Device found at 0x%02X", addr);
            if (addr == ADDR_MAX30205) Serial.print(" (MAX30205)");
            if (addr == ADDR_MAX30101) Serial.print(" (MAX30101)");
            Serial.println();
            found++;
        }
    }
    if (found == 0) {
        Serial.println("[I2C] WARNING: No I2C devices found! Check SDA/SCL wiring and 3.3V power.");
    }
}

static bool initMax30205() {
    Wire.beginTransmission(ADDR_MAX30205);
    if (Wire.endTransmission() != 0) {
        return false;
    }
    Wire.beginTransmission(ADDR_MAX30205);
    Wire.write(0x01); // Config register
    Wire.write(0x00); // Normal continuous conversion
    return (Wire.endTransmission() == 0);
}

static bool readMax30205(float& tempC) {
    Wire.beginTransmission(ADDR_MAX30205);
    Wire.write(0x00);
    if (Wire.endTransmission(false) != 0) {
        return false;
    }
    if (Wire.requestFrom((uint8_t)ADDR_MAX30205, (uint8_t)2) != 2) {
        return false;
    }
    uint8_t msb = Wire.read();
    uint8_t lsb = Wire.read();
    int16_t raw = (int16_t)((msb << 8) | lsb);
    tempC = raw * 0.00390625f;
    return true;
}

static void pollI2CSensors() {
    // 1. MAX30205 Body Temperature
    if (hasMax30205) {
        float t = 0.0f;
        working.tempValid = readMax30205(t);
        if (working.tempValid) {
            working.bodyTempC = t;
        }
    } else {
        working.tempValid = false;
        working.bodyTempC = 0.0f;
    }

    // 2. MAX30101 Pulse Oximeter & Heart Rate
    if (hasMax30101) {
        uint32_t ir  = max30101.getIR();
        uint32_t red = max30101.getRed();
        working.irRaw  = ir;
        working.redRaw = red;
        working.fingerDetected = (ir > 50000);

        if (working.fingerDetected) {
            if (checkForBeat(ir)) {
                uint32_t now = millis();
                if (hasLastBeat) {
                    uint32_t delta = now - lastBeatMs;
                    if (delta > 0) {
                        float bpm = 60.0f / (delta / 1000.0f);
                        if (bpm > 30.0f && bpm < 220.0f) {
                            rates[rateSpot++] = (uint8_t)bpm;
                            rateSpot %= RATE_SIZE;
                            if (rateCount < RATE_SIZE) rateCount++;
                            int sum = 0;
                            for (uint8_t i = 0; i < rateCount; i++) sum += rates[i];
                            currentBpm = (float)sum / rateCount;
                        }
                    }
                }
                lastBeatMs = now;
                hasLastBeat = true;
            }
            working.heartRateBpm = currentBpm;

            if (ir > 0) {
                float ratio = (float)red / (float)ir;
                float estSpo2 = 110.0f - 25.0f * ratio;
                working.spo2Percent = constrain(estSpo2, 70.0f, 100.0f);
            }
        } else {
            hasLastBeat = false;
            rateCount = 0;
            rateSpot = 0;
            currentBpm = 0.0f;
            working.heartRateBpm = 0.0f;
            working.spo2Percent  = 0.0f;
        }
    } else {
        working.fingerDetected = false;
        working.heartRateBpm   = 0.0f;
        working.spo2Percent    = 0.0f;
        working.irRaw          = 0;
        working.redRaw         = 0;
    }
}

bool init() {
    Wire.begin(PIN_I2C_SDA, PIN_I2C_SCL, I2C_FREQ_HZ);
    scanI2CBus();

    hasMax30205 = initMax30205();
    Serial.printf("[Sensors] MAX30205 @ 0x%02X: %s\n",
                  ADDR_MAX30205, hasMax30205 ? "OK" : "NOT FOUND");

    hasMax30101 = max30101.begin(Wire, I2C_SPEED_FAST, ADDR_MAX30101);
    if (hasMax30101) {
        max30101.setup(60, 4, 2, 100, 411, 4096);
        max30101.setPulseAmplitudeRed(0x1F);
        max30101.setPulseAmplitudeIR(0x1F);
        max30101.setPulseAmplitudeGreen(0);
    }
    Serial.printf("[Sensors] MAX30101 @ 0x%02X: %s\n",
                  ADDR_MAX30101, hasMax30101 ? "OK" : "NOT FOUND");

    pinMode(PIN_AD8232_LO_PLUS, INPUT);
    pinMode(PIN_AD8232_LO_MINUS, INPUT);
    analogReadResolution(12);
    analogSetAttenuation(ADC_11db);
    Serial.printf("[Sensors] AD8232 configured (OUT=GPIO%d, LO+=GPIO%d, LO-=GPIO%d)\n",
                  PIN_AD8232_OUT, PIN_AD8232_LO_PLUS, PIN_AD8232_LO_MINUS);

    working = {};
    working.simulated = (SIM_MODE != 0);
    return hasMax30205 || hasMax30101;
}

bool tick(VitalsData& out) {
    // 1. Sample AD8232 at full 100 Hz
    bool loPlus  = (digitalRead(PIN_AD8232_LO_PLUS) == HIGH);
    bool loMinus = (digitalRead(PIN_AD8232_LO_MINUS) == HIGH);
    working.ecgLeadsOff = loPlus || loMinus;

    int sample = working.ecgLeadsOff ? 2048 : analogRead(PIN_AD8232_OUT);
    working.ecgRaw = sample;
    if (working.ecgSampleCount < ECG_BATCH_SIZE) {
        working.ecgSamples[working.ecgSampleCount++] = (int16_t)sample;
    }

    // 2. Poll slower I2C sensors every I2C_POLL_DIVIDER ticks (50 ms = 20 Hz)
    if (tickCounter % I2C_POLL_DIVIDER == 0) {
        pollI2CSensors();
    }
    tickCounter++;

    // 3. Emit completed batch every ECG_BATCH_SIZE ticks (250 ms)
    if (working.ecgSampleCount >= ECG_BATCH_SIZE) {
        working.timestampMs = millis();
        working.seq = ++packetSeq;
        working.simulated = (SIM_MODE != 0);
        out = working;
        working.ecgSampleCount = 0;
        return true;
    }
    return false;
}

} // namespace Sensors
