#include "ConfigurationManager.h"

void ConfigurationManager::begin() {
  cfg_.site = APP_SITE;
  cfg_.machine = APP_MACHINE;
  cfg_.deviceId = APP_MACHINE;
  cfg_.topicRoot = APP_TOPIC_ROOT;
  cfg_.wifiSsid = APP_WIFI_SSID;
  cfg_.wifiPassword = APP_WIFI_PASSWORD;
  cfg_.mqttHost = APP_MQTT_HOST;
  cfg_.mqttPort = APP_MQTT_PORT;
  cfg_.mqttUsername = APP_MQTT_USERNAME;
  cfg_.mqttPassword = APP_MQTT_PASSWORD;

  char mac[16];
  snprintf(mac, sizeof(mac), "%012llX", static_cast<unsigned long long>(ESP.getEfuseMac()));
  clientId_ = String(cfg_.deviceId) + "-" + String(mac + 6);
}

void ConfigurationManager::update() {}

const DeviceConfig& ConfigurationManager::config() const { return cfg_; }

String ConfigurationManager::topic(const char* suffix) const {
  return String(cfg_.topicRoot) + "/" + cfg_.site + "/" + cfg_.machine + "/" + suffix;
}

String ConfigurationManager::mqttClientId() const { return clientId_; }
