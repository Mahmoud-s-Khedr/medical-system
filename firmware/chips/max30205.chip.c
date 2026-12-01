// Wokwi Custom Chip: MAX30205 Human Body Temperature Sensor (I2C 0x48)
#include "wokwi-api.h"

#define MAX30205_I2C_ADDR 0x48

typedef struct {
    uint32_t temp_attr;
    uint32_t connected_attr;
    uint8_t reg_addr;
    uint8_t config_reg;
    uint8_t write_idx;
    uint8_t read_idx;
    int16_t latched_raw;
} chip_state_t;

static chip_state_t g_chip;

static bool on_i2c_connect(void *user_data, uint32_t address, bool read) {
    chip_state_t *chip = (chip_state_t *)user_data;
    (void)address;
    if (read) {
        chip->read_idx = 0;
    } else {
        chip->write_idx = 0;
    }
    return attr_read(chip->connected_attr) != 0; // ACK only when present
}

static bool on_i2c_write(void *user_data, uint8_t data) {
    chip_state_t *chip = (chip_state_t *)user_data;
    if (chip->write_idx == 0) {
        chip->reg_addr = data;
    } else if (chip->reg_addr == 0x01) {
        chip->config_reg = data;
    }
    chip->write_idx++;
    return true; // ACK
}

static uint8_t on_i2c_read(void *user_data) {
    chip_state_t *chip = (chip_state_t *)user_data;
    uint8_t val = 0x00;

    if (chip->reg_addr == 0x00) {
        // Temperature register: 16-bit signed big-endian, 1/256 C per LSB
        if (chip->read_idx == 0) {
            float temp_c = attr_read_float(chip->temp_attr);
            chip->latched_raw = (int16_t)(temp_c * 256.0f);
            val = (uint8_t)((chip->latched_raw >> 8) & 0xFF);
        } else if (chip->read_idx == 1) {
            val = (uint8_t)(chip->latched_raw & 0xFF);
        }
    } else if (chip->reg_addr == 0x01) {
        val = chip->config_reg;
    }

    chip->read_idx++;
    return val;
}

void chip_init(void) {
    chip_state_t *chip = &g_chip;
    chip->reg_addr = 0x00;
    chip->config_reg = 0x00;
    chip->connected_attr = attr_init("connected", 1);
    chip->temp_attr = attr_init_float("temperature", 36.8f);

    const i2c_config_t i2c_config = {
        .user_data = chip,
        .address = MAX30205_I2C_ADDR,
        .scl = pin_init("SCL", INPUT),
        .sda = pin_init("SDA", INPUT),
        .connect = on_i2c_connect,
        .read = on_i2c_read,
        .write = on_i2c_write,
        .disconnect = 0,
    };
    i2c_init(&i2c_config);
}
