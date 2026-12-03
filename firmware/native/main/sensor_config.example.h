#pragma once
// Copy to the ignored sensor_config.h to match the actual MAX30205 address pins.
// The current physical test board responds at 0x4c; the simulator uses 0x48.
#define RAW_TEMPERATURE_I2C_ADDRESS 0x48
