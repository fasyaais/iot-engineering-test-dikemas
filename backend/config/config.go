package config

import (
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

const defaultTopicRoot = "factory/fasyaais-demo9a3f"

type Config struct {
	Port          string
	DatabaseURL   string
	MQTTURL       string
	MQTTClientID  string
	MQTTUsername  string
	MQTTPassword  string
	MQTTTopicRoot string
	OfflineAfter  time.Duration
	CommandTTL    time.Duration
	DashboardDir  string
}

func Load() Config {
	_ = godotenv.Load()

	return Config{
		Port:          env("PORT", "8080"),
		DatabaseURL:   env("DATABASE_URL", "postgres://iot:iot@localhost:5432/iot?sslmode=disable"),
		MQTTURL:       env("MQTT_URL", "tcp://broker.hivemq.com:1883"),
		MQTTClientID:  env("MQTT_CLIENT_ID", "factory-backend"),
		MQTTUsername:  env("MQTT_USERNAME", ""),
		MQTTPassword:  env("MQTT_PASSWORD", ""),
		MQTTTopicRoot: env("MQTT_TOPIC_ROOT", defaultTopicRoot),
		OfflineAfter:  time.Duration(envInt("OFFLINE_AFTER_SECONDS", 15)) * time.Second,
		CommandTTL:    time.Duration(envInt("COMMAND_TTL_SECONDS", 10)) * time.Second,
		DashboardDir:  env("DASHBOARD_DIR", "../dashboard"),
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func envInt(key string, fallback int) int {
	value := os.Getenv(key)
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
