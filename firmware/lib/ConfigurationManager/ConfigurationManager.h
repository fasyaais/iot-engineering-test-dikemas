#pragma once

#include <Arduino.h>

#include "app_config.h"

struct DeviceConfig {
  const char* site;
  const char* machine;
  const char* deviceId;
  const char* topicRoot;
  const char* wifiSsid;
  const char* wifiPassword;
  const char* mqttHost;
  uint16_t mqttPort;
  const char* mqttUsername;
  const char* mqttPassword;
};

class ConfigurationManager {
 public:
  void begin();
  void update();
  const DeviceConfig& config() const;
  String topic(const char* suffix) const;
  String mqttClientId() const;

 private:
  DeviceConfig cfg_{};
  String clientId_;
};

