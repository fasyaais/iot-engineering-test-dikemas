package telemetry

import "time"

type Payload struct {
	DeviceID     string  `json:"device_id"`
	Timestamp    *int64  `json:"timestamp"`
	Sequence     int64   `json:"sequence"`
	Vibration    float64 `json:"vibration"`
	Current      float64 `json:"current"`
	MotorStatus  bool    `json:"motor_status"`
	RelayStatus  bool    `json:"relay_status"`
	ValvePercent int     `json:"valve_percent"`
	AlarmStatus  bool    `json:"alarm_status"`
	OutputsOK    bool    `json:"outputs_ok"`
	DeviceStatus string  `json:"device_status"`
}

type Sample struct {
	Sequence     int64      `json:"sequence"`
	Timestamp    *time.Time `json:"timestamp,omitempty"`
	ReceivedAt   time.Time  `json:"receivedAt"`
	Vibration    float64    `json:"vibration"`
	Current      float64    `json:"current"`
	MotorStatus  bool       `json:"motorStatus"`
	RelayStatus  bool       `json:"relayStatus"`
	ValvePercent int        `json:"valvePercent"`
	AlarmStatus  bool       `json:"alarmStatus"`
	OutputsOK    bool       `json:"outputsOk"`
	DeviceStatus string     `json:"deviceStatus"`
}
