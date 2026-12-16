#pragma once

#ifndef APP_TOPIC_ROOT
#define APP_TOPIC_ROOT "factory/fasyaais-demo9a3f"
#endif

#ifndef APP_SITE
#define APP_SITE "plant-a"
#endif

#ifndef APP_MACHINE
#define APP_MACHINE "press-01"
#endif

#ifndef APP_WIFI_SSID
#define APP_WIFI_SSID "Wokwi-GUEST"
#endif

#ifndef APP_WIFI_PASSWORD
#define APP_WIFI_PASSWORD ""
#endif

#ifndef APP_MQTT_HOST
#define APP_MQTT_HOST "broker.hivemq.com"
#endif

#ifndef APP_MQTT_PORT
#define APP_MQTT_PORT 8883
#endif

#ifndef APP_MQTT_TLS
#define APP_MQTT_TLS 1
#endif

#ifndef APP_MQTT_ROOT_CA
#define APP_MQTT_ROOT_CA ""
#endif

#ifndef APP_MQTT_USERNAME
#define APP_MQTT_USERNAME ""
#endif

#ifndef APP_MQTT_PASSWORD
#define APP_MQTT_PASSWORD ""
#endif

namespace Pins {
constexpr uint8_t PotVibration = 1;
constexpr uint8_t PotCurrent = 2;
constexpr uint8_t OledSda = 8;
constexpr uint8_t OledScl = 9;
constexpr uint8_t BtnStart = 10;
constexpr uint8_t BtnStop = 11;
constexpr uint8_t BtnReset = 12;
constexpr uint8_t EStop = 13;
constexpr uint8_t SimNetLoss = 14;
constexpr uint8_t RelayMotor = 15;
constexpr uint8_t Buzzer = 16;
constexpr uint8_t LedGreen = 17;
constexpr uint8_t LedYellow = 18;
constexpr uint8_t LedRed = 21;
constexpr uint8_t ServoValve = 7;
constexpr uint8_t OledAddress = 0x3C;
}  // namespace Pins

constexpr uint32_t kSensorIntervalMs = 500;
constexpr uint32_t kTelemetryIntervalMs = 2000;
constexpr uint32_t kDisplayIntervalMs = 300;
constexpr uint32_t kButtonDebounceMs = 35;
