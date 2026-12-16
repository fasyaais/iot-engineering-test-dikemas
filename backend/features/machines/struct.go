package machines

import (
	"encoding/json"
	"errors"
	"time"
)

var ErrNotFound = errors.New("machine not found")

type Machine struct {
	ID           string          `json:"id"`
	Site         string          `json:"site"`
	Name         string          `json:"name"`
	Online       bool            `json:"online"`
	LastSeenAt   *time.Time      `json:"lastSeenAt"`
	LastSnapshot json.RawMessage `json:"lastSnapshot,omitempty"`
}
