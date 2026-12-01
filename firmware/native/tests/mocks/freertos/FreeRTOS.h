#pragma once
#include <cstdint>
using TickType_t = uint32_t;
#define pdMS_TO_TICKS(ms) ((ms) / 2) // Firmware uses a 500 Hz RTOS tick.
