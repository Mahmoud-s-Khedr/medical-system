// Wokwi Custom Chip: MAX30102 Pulse Oximeter & Heart Rate Sensor (I2C 0x57)
// Raw red/IR acquisition model; PARTID 0x15 is shared by MAX3010x models.
#include "wokwi-api.h"

#define MAX30102_I2C_ADDR 0x57
#define REG_FIFO_WRITE_PTR 0x04
#define REG_FIFO_OVERFLOW 0x05
#define REG_FIFO_READ_PTR 0x06
#define REG_FIFO_DATA 0x07
#define REG_MODE_CONFIG 0x09
#define REG_REVISION_ID 0xFE
#define REG_PART_ID 0xFF

#define FIFO_DEPTH 32

typedef struct {
    uint32_t red;
    uint32_t ir;
} fifo_sample_t;

typedef struct {
    uint8_t regs[256];
    fifo_sample_t fifo[FIFO_DEPTH];
    uint8_t reg_addr;
    uint8_t write_idx;
    uint8_t fifo_byte_idx; // 0..5 within current Red(3B)+IR(3B) sample
    uint32_t finger_attr;
    uint32_t hr_attr;
    uint32_t spo2_attr;
    float phase;
    timer_t timer;
    uint8_t count;
    fifo_sample_t latched;
    uint32_t connected_attr;
    uint32_t rejected_writes; // Detect reserved/read-only register access in host tests.
} chip_state_t;

static chip_state_t g_chip;

static float gaussian(float x, float center, float width) {
    float d = (x - center) / width;
    float x2 = d * d;
    if (x2 > 12.0f)
        return 0.0f;
    float t =
        1.0f + x2 + 0.5f * x2 * x2 + 0.1666667f * x2 * x2 * x2 + 0.0416667f * x2 * x2 * x2 * x2;
    return 1.0f / t;
}

static void on_timer(void *user_data) {
    chip_state_t *chip = (chip_state_t *)user_data;

    if ((chip->regs[REG_MODE_CONFIG] & 0x80) || (chip->regs[REG_MODE_CONFIG] & 7) != 3)
        return;
    uint32_t finger = attr_read(chip->finger_attr);
    uint32_t ir_val = 2000;
    uint32_t red_val = 1800;

    if (finger) {
        float bpm = attr_read_float(chip->hr_attr);
        float spo2 = attr_read_float(chip->spo2_attr);
        if (bpm < 30.0f)
            bpm = 30.0f;
        if (bpm > 220.0f)
            bpm = 220.0f;
        if (spo2 < 70.0f)
            spo2 = 70.0f;
        if (spo2 > 100.0f)
            spo2 = 100.0f;

        static const unsigned rates[] = {50, 100, 200, 400, 800, 1000, 1600, 3200};
        unsigned rate = rates[(chip->regs[0x0a] >> 2) & 7];
        unsigned averaging = 1u << ((chip->regs[0x08] >> 5) & 7);
        if (averaging > 32)
            averaging = 32;
        chip->phase += (bpm / 60.0f) * averaging / rate;
        while (chip->phase >= 1.0f) {
            chip->phase -= 1.0f;
        }

        // Photoplethysmogram (PPG) pulse: sharp systolic peak + small dicrotic notch
        float pulse = 1.00f * gaussian(chip->phase, 0.20f, 0.055f) +
                      0.30f * gaussian(chip->phase, 0.42f, 0.090f);

        float ir_f = 85000.0f + pulse * 6000.0f;
        // Synthetic waveform control only; this does not validate physiological accuracy.
        float ratio = (110.0f - spo2) / 25.0f;
        float red_f = ir_f * ratio;

        ir_val = (uint32_t)ir_f;
        red_val = (uint32_t)red_f;
    }

    if (chip->count == FIFO_DEPTH) {
        if (chip->regs[REG_FIFO_OVERFLOW] < 31)
            chip->regs[REG_FIFO_OVERFLOW]++;
        if (!(chip->regs[0x08] & 0x10))
            return;
        chip->regs[REG_FIFO_READ_PTR] = (chip->regs[REG_FIFO_READ_PTR] + 1) & 31;
        chip->count--;
    }
    uint8_t wr = chip->regs[REG_FIFO_WRITE_PTR] & 0x1F;
    chip->fifo[wr].red = red_val & 0x3FFFF;
    chip->fifo[wr].ir = ir_val & 0x3FFFF;
    chip->regs[REG_FIFO_WRITE_PTR] = (wr + 1) & 0x1F;
    chip->count++;
}

static bool on_i2c_connect(void *user_data, uint32_t address, bool read) {
    chip_state_t *chip = (chip_state_t *)user_data;
    (void)address;
    if (!read) {
        chip->write_idx = 0;
    }
    return attr_read(chip->connected_attr) != 0;
}

static bool on_i2c_write(void *user_data, uint8_t data) {
    chip_state_t *chip = (chip_state_t *)user_data;
    if (chip->write_idx == 0) {
        chip->reg_addr = data;
    } else {
        // MAX30102 register map: only documented writable addresses are accepted.
        // In particular 0x0e is reserved, not a third LED amplitude register.
        uint8_t reg = chip->reg_addr;
        if (!((reg >= 0x02 && reg <= 0x0a) || reg == 0x0c || reg == 0x0d ||
              reg == 0x11 || reg == 0x12 || reg == 0x21)) {
            chip->rejected_writes++;
            return false;
        }
        if (chip->reg_addr == REG_MODE_CONFIG && (data & 0x40)) {
            // Soft reset bit clears immediately
            for (unsigned i = 0; i < 0xfe; i++)
                chip->regs[i] = 0;
            chip->regs[REG_FIFO_WRITE_PTR] = 0;
            chip->regs[REG_FIFO_READ_PTR] = 0;
            chip->regs[REG_FIFO_OVERFLOW] = 0;
            chip->fifo_byte_idx = 0;
            chip->count = 0;
            chip->regs[0x08] = 0;
            chip->regs[0x0a] = 0;
        } else {
            chip->regs[chip->reg_addr] = data;
            if (chip->reg_addr == REG_FIFO_READ_PTR || chip->reg_addr == REG_FIFO_WRITE_PTR) {
                chip->fifo_byte_idx = 0;
                chip->count = (chip->regs[REG_FIFO_WRITE_PTR] - chip->regs[REG_FIFO_READ_PTR]) & 31;
            }
        }
        if (chip->reg_addr == 0x0a || chip->reg_addr == 0x08 || chip->reg_addr == REG_MODE_CONFIG) {
            static const unsigned rates[] = {50, 100, 200, 400, 800, 1000, 1600, 3200};
            unsigned avg = 1u << ((chip->regs[0x08] >> 5) & 7);
            if (avg > 32)
                avg = 32;
            timer_start(chip->timer, 1000000u * avg / rates[(chip->regs[0x0a] >> 2) & 7], true);
        }
        chip->reg_addr++;
    }
    chip->write_idx++;
    return true;
}

static uint8_t on_i2c_read(void *user_data) {
    chip_state_t *chip = (chip_state_t *)user_data;

    if (chip->reg_addr == REG_FIFO_DATA) {
        if (chip->fifo_byte_idx == 0) {
            if (!chip->count)
                return 0;
            uint8_t rd = chip->regs[REG_FIFO_READ_PTR] & 0x1F;
            chip->latched = chip->fifo[rd];
            // Datasheet: read pointer advances on the first byte of a sample.
            chip->regs[REG_FIFO_READ_PTR] = (rd + 1) & 0x1f;
            chip->count--;
            chip->regs[REG_FIFO_OVERFLOW] = 0;
        }
        fifo_sample_t *s = &chip->latched;
        uint8_t out = 0;

        switch (chip->fifo_byte_idx) {
        case 0:
            out = (uint8_t)((s->red >> 16) & 0x03);
            break;
        case 1:
            out = (uint8_t)((s->red >> 8) & 0xFF);
            break;
        case 2:
            out = (uint8_t)(s->red & 0xFF);
            break;
        case 3:
            out = (uint8_t)((s->ir >> 16) & 0x03);
            break;
        case 4:
            out = (uint8_t)((s->ir >> 8) & 0xFF);
            break;
        case 5:
            out = (uint8_t)(s->ir & 0xFF);
            break;
        }

        chip->fifo_byte_idx++;
        if (chip->fifo_byte_idx >= 6) {
            chip->fifo_byte_idx = 0;
        }
        return out;
    }

    uint8_t val = chip->regs[chip->reg_addr];
    chip->reg_addr++;
    return val;
}

void chip_init(void) {
    chip_state_t *chip = &g_chip;
    for (int i = 0; i < 256; i++)
        chip->regs[i] = 0;

    chip->regs[REG_REVISION_ID] = 0x03;
    chip->regs[REG_PART_ID] = 0x15; // Compatibility ID, not unique model identification
    chip->fifo_byte_idx = 0;
    chip->count = 0;
    chip->rejected_writes = 0;
    chip->phase = 0.0f;

    chip->connected_attr = attr_init("connected", 1);
    chip->finger_attr = attr_init("fingerPresent", 1);
    chip->hr_attr = attr_init_float("heartRate", 74.0f);
    chip->spo2_attr = attr_init_float("spo2", 98.5f);

    const i2c_config_t i2c_config = {
        .user_data = chip,
        .address = MAX30102_I2C_ADDR,
        .scl = pin_init("SCL", INPUT),
        .sda = pin_init("SDA", INPUT),
        .connect = on_i2c_connect,
        .read = on_i2c_read,
        .write = on_i2c_write,
        .disconnect = 0,
    };
    i2c_init(&i2c_config);

    const timer_config_t timer_cfg = {
        .user_data = chip,
        .callback = on_timer,
    };
    chip->timer = timer_init(&timer_cfg);
    timer_start(chip->timer, 20000, true); // reset rate 50Hz; configuration restarts timer
}
