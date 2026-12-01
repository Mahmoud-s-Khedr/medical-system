// Wokwi Custom Chip: AD8232 Single-Lead ECG Heart Rate Monitor
// Outputs a real 0-3.3V analog P-QRS-T waveform on OUT and digital leads-off on LO_PLUS/LO_MINUS.
#include "wokwi-api.h"

typedef struct {
    pin_t out_pin;
    pin_t lo_plus_pin;
    pin_t lo_minus_pin;
    uint32_t hr_attr;
    uint32_t leads_off_attr;
    float phase;
} chip_state_t;

static chip_state_t g_chip;

// Self-contained Gaussian bump (no libm required for wasm32 -nostdlib)
static float gaussian(float x, float center, float width) {
    float d = (x - center) / width;
    float x2 = d * d;
    if (x2 > 12.0f)
        return 0.0f;
    // Accurate Padé-like approximation of exp(-x2)
    float t =
        1.0f + x2 + 0.5f * x2 * x2 + 0.1666667f * x2 * x2 * x2 + 0.0416667f * x2 * x2 * x2 * x2;
    return 1.0f / t;
}

static float ecg_waveform(float phase) {
    float p = 0.12f * gaussian(phase, 0.16f, 0.030f);
    float q = -0.15f * gaussian(phase, 0.28f, 0.012f);
    float r = 1.00f * gaussian(phase, 0.30f, 0.014f);
    float s = -0.25f * gaussian(phase, 0.33f, 0.015f);
    float t = 0.28f * gaussian(phase, 0.52f, 0.055f);
    return p + q + r + s + t;
}

static void on_timer(void *user_data) {
    chip_state_t *chip = (chip_state_t *)user_data;

    uint32_t leads_off = attr_read(chip->leads_off_attr);
    pin_write(chip->lo_plus_pin, leads_off ? HIGH : LOW);
    pin_write(chip->lo_minus_pin, LOW);

    if (leads_off) {
        pin_dac_write(chip->out_pin, 0.0f);
        return;
    }

    float bpm = attr_read_float(chip->hr_attr);
    if (bpm < 30.0f)
        bpm = 30.0f;
    if (bpm > 220.0f)
        bpm = 220.0f;

    // Analog update every 1ms, faster than the 500Hz ADC task
    chip->phase += (bpm / 60.0f) * 0.001f;
    while (chip->phase >= 1.0f) {
        chip->phase -= 1.0f;
    }

    float ecg = ecg_waveform(chip->phase);
    // Center at 1.65V (mid-rail of 3.3V), swing up to ~2.95V on R-peak
    float voltage = 1.65f + ecg * 1.30f;
    if (voltage < 0.0f)
        voltage = 0.0f;
    if (voltage > 3.3f)
        voltage = 3.3f;

    pin_dac_write(chip->out_pin, voltage);
}

void chip_init(void) {
    chip_state_t *chip = &g_chip;
    chip->phase = 0.0f;

    chip->out_pin = pin_init("OUT", ANALOG);
    chip->lo_plus_pin = pin_init("LO_PLUS", OUTPUT_LOW);
    chip->lo_minus_pin = pin_init("LO_MINUS", OUTPUT_LOW);

    chip->hr_attr = attr_init_float("heartRate", 74.0f);
    chip->leads_off_attr = attr_init("leadsOff", 0);

    const timer_config_t timer_cfg = {
        .user_data = chip,
        .callback = on_timer,
    };
    timer_t timer = timer_init(&timer_cfg);
    timer_start(timer, 1000, true); // 1kHz analog update
}
