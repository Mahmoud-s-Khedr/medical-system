#pragma once
// Copy to mqtt_config.h and use the broker's LAN address (not localhost).
// Empty URI disables MQTT; acquisition continues and counts discarded batches.
// ESP-MQTT uses mqtt://HOST:1883 for TCP. The Go backend's tcp:// scheme is not supported here.
#define RAW_MQTT_BROKER_URI ""
