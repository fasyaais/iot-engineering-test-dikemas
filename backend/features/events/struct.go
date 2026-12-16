package events

import "time"

type Payload struct {
	Schema   int     `json:"schema"`
	DeviceID string  `json:"deviceId"`
	EventID  string  `json:"eventId"`
	TS       *int64  `json:"ts"`
	Type     string  `json:"type"`
	Cause    string  `json:"cause"`
	Severity string  `json:"severity"`
	Value    float64 `json:"value"`
}

type Event struct {
	EventID  string    `json:"eventId"`
	TS       time.Time `json:"ts"`
	Received time.Time `json:"receivedAt"`
	Type     string    `json:"type"`
	Cause    string    `json:"cause"`
	Severity string    `json:"severity"`
	Value    float64   `json:"value"`
}

type ServerEvent struct {
	EventID  string
	Type     string
	Cause    string
	Severity string
	Value    float64
}
