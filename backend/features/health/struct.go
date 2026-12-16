package health

import "context"

type Pinger interface {
	Ping(ctx context.Context) error
}

type Connectivity interface {
	IsConnected() bool
}

type Status struct {
	Status        string `json:"status"`
	Database      bool   `json:"database"`
	MQTTConnected bool   `json:"mqttConnected"`
}
