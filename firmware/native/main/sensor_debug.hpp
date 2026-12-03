#pragma once
#include "sensors.hpp"

namespace acquisition {
// Acquisition only copies state; formatting and UART run in a separate task.
void debug_sensor_record(const raw::Record &record);
void debug_sensor_error(raw::Record::Kind kind, esp_err_t error, const char *operation);
void sensor_debug_task(void *);
}
