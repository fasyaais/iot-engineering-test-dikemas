package telemetry

import (
	"testing"
	"time"
)

func TestDecodePayload(t *testing.T) {
	raw := []byte(`{
		"device_id": "press-01",
		"timestamp": 1797420000,
		"sequence": 42,
		"vibration": 0.21,
		"current": 2.31,
		"motor_status": true,
		"relay_status": true,
		"device_status": "RUNNING"
	}`)

	payload, err := decodePayload(raw)
	if err != nil {
		t.Fatalf("decodePayload() error = %v", err)
	}
	if payload.DeviceID != "press-01" || payload.Sequence != 42 {
		t.Fatalf("unexpected identity fields: %+v", payload)
	}
	if payload.DeviceStatus != "RUNNING" || !payload.MotorStatus || !payload.RelayStatus {
		t.Fatalf("unexpected status fields: %+v", payload)
	}
	if payload.Vibration != 0.21 || payload.Current != 2.31 {
		t.Fatalf("unexpected metric fields: %+v", payload)
	}
}

func TestDecodePayloadRejectsMalformedPayload(t *testing.T) {
	if _, err := decodePayload([]byte(`{not json`)); err == nil {
		t.Fatalf("expected error for malformed json")
	}
	if _, err := decodePayload([]byte(`{"sequence":1,"device_status":"IDLE"}`)); err == nil {
		t.Fatalf("expected error for missing device_id")
	}
	if _, err := decodePayload([]byte(`{"device_id":"press-01","sequence":1}`)); err == nil {
		t.Fatalf("expected error for missing device_status")
	}
}

func TestDeviceTime(t *testing.T) {
	if deviceTime(nil) != nil {
		t.Fatalf("nil timestamp should return nil")
	}
	zero := int64(0)
	if deviceTime(&zero) != nil {
		t.Fatalf("zero timestamp should return nil")
	}
	seconds := int64(1797420000)
	got := deviceTime(&seconds)
	if got == nil {
		t.Fatalf("expected time value")
	}
	want := time.Unix(seconds, 0).UTC()
	if !got.Equal(want) || got.Location() != time.UTC {
		t.Fatalf("deviceTime() = %v, want %v", got, want)
	}
}
