#pragma once
#include "sensor_types.h"

namespace Sensors {
    bool init();
    // Called at 100 Hz (every 10 ms). Returns true when a full ECG batch is ready to ship.
    bool tick(VitalsData& out);
}
