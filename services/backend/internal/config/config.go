package config

import (
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr          string
	DBPath            string
	ProcessingEnabled bool
	MQTTEnabled       bool
	MQTTBroker        string
	MQTTTopic         string
	MQTTClient        string
}

func Load() Config {
	return Config{
		ProcessingEnabled: envBool("PROCESSING_ENABLED", true),
		HTTPAddr:          envOr("HTTP_ADDR", ":8080"),
		DBPath:            envOr("DB_PATH", "./data/medical.db"),
		MQTTEnabled:       envBool("MQTT_ENABLED", true),
		MQTTBroker:        envOr("MQTT_BROKER", "tcp://localhost:1883"),
		MQTTTopic:         envOr("MQTT_TOPIC", "health/+/vitals"),
		MQTTClient:        envOr("MQTT_CLIENT_ID", "medical-backend-ingest"),
	}
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envBool(key string, fallback bool) bool {
	if v := os.Getenv(key); v != "" {
		if b, err := strconv.ParseBool(v); err == nil {
			return b
		}
	}
	return fallback
}
