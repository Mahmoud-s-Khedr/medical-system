#pragma once
#include "sensor_types.h"

namespace TelemetryNet {
    void init();
    void enqueueTelemetry(const VitalsData& batch);
    void loop();
    bool isConnected();
    const char* deviceId();
}
