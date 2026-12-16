package database_test

import (
	"context"
	"errors"
	"os"
	"sync"
	"testing"
	"time"

	"iotbackend/database"
	"iotbackend/features/commands"
	"iotbackend/features/events"
	"iotbackend/features/machines"
	"iotbackend/features/telemetry"
)

type fakePublisher struct {
	mu     sync.Mutex
	topics []string
	fail   bool
}

func (f *fakePublisher) Publish(_ context.Context, topic string, _ []byte, _ byte, _ bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail {
		return errors.New("publish disabled")
	}
	f.topics = append(f.topics, topic)
	return nil
}

func (f *fakePublisher) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.topics)
}

func TestServicesWithDatabase(t *testing.T) {
	databaseURL := os.Getenv("TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping database integration test")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := database.Connect(ctx, databaseURL)
	if err != nil {
		t.Fatalf("connect database: %v", err)
	}
	defer pool.Close()

	if err := database.Migrate(ctx, pool); err != nil {
		t.Fatalf("migrate database: %v", err)
	}

	cleanup := func() {
		_, _ = pool.Exec(context.Background(), `TRUNCATE commands, events, telemetry, machines CASCADE`)
	}
	cleanup()
	defer cleanup()

	machinesService := machines.NewService(machines.NewRepository(pool))
	telemetryService := telemetry.NewService(telemetry.NewRepository(pool), machinesService, nil)
	eventsService := events.NewService(events.NewRepository(pool), machinesService, nil)
	publisher := &fakePublisher{}
	commandsService := commands.NewService(commands.NewRepository(pool), machinesService, publisher,
		"factory/test", 5*time.Second, nil)

	now := time.Now().UTC().Truncate(time.Millisecond)
	telemetryRaw := []byte(`{
		"device_id": "press-01",
		"timestamp": null,
		"sequence": 7,
		"vibration": 0.21,
		"current": 2.31,
		"motor_status": true,
		"relay_status": true,
		"valve_percent": 90,
		"alarm_status": false,
		"outputs_ok": true,
		"device_status": "RUNNING"
	}`)

	if err := telemetryService.Ingest(ctx, "plant-a", "press-01", telemetryRaw, now); err != nil {
		t.Fatalf("ingest telemetry: %v", err)
	}
	if err := telemetryService.Ingest(ctx, "plant-a", "press-01", telemetryRaw, now.Add(time.Second)); err != nil {
		t.Fatalf("ingest duplicate telemetry: %v", err)
	}

	machine, err := machinesService.Get(ctx, "press-01")
	if err != nil {
		t.Fatalf("get machine: %v", err)
	}
	if !machine.Online || machine.Site != "plant-a" || machine.LastSeenAt == nil {
		t.Fatalf("unexpected machine after ingest: %+v", machine)
	}
	if len(machine.LastSnapshot) == 0 {
		t.Fatalf("expected last snapshot to be stored")
	}

	var telemetryCount int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM telemetry`).Scan(&telemetryCount); err != nil {
		t.Fatalf("count telemetry: %v", err)
	}
	if telemetryCount != 1 {
		t.Fatalf("telemetry count = %d, want 1 (idempotent ingest)", telemetryCount)
	}

	history, err := telemetryService.History(ctx, "press-01", 10, nil, nil)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if len(history) != 1 || history[0].Sequence != 7 || history[0].DeviceStatus != "RUNNING" ||
		history[0].ValvePercent != 90 || history[0].AlarmStatus || !history[0].OutputsOK {
		t.Fatalf("unexpected history: %+v", history)
	}

	eventRaw := []byte(`{
		"schema": 1,
		"deviceId": "press-01",
		"eventId": "evt-1",
		"ts": null,
		"type": "FAULT_TRIGGERED",
		"cause": "VIBRATION",
		"severity": "critical",
		"value": 0.72
	}`)
	if err := eventsService.Ingest(ctx, "plant-a", "press-01", eventRaw, now); err != nil {
		t.Fatalf("ingest event: %v", err)
	}
	if err := eventsService.Ingest(ctx, "plant-a", "press-01", eventRaw, now); err != nil {
		t.Fatalf("ingest duplicate event: %v", err)
	}
	if err := eventsService.Record(ctx, "press-01", events.ServerEvent{
		EventID:  "server-1",
		Type:     "MACHINE_OFFLINE",
		Cause:    "HEARTBEAT_TIMEOUT",
		Severity: "warning",
	}, now); err != nil {
		t.Fatalf("record server event: %v", err)
	}
	eventList, err := eventsService.List(ctx, "press-01", 10)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(eventList) != 2 {
		t.Fatalf("event count = %d, want 2", len(eventList))
	}

	command, err := commandsService.Create(ctx, "press-01", commands.CreateRequest{Command: " start "})
	if err != nil {
		t.Fatalf("create command: %v", err)
	}
	if command.Command != "START" || command.Status != "sent" {
		t.Fatalf("unexpected created command: %+v", command)
	}
	if publisher.count() != 1 || publisher.topics[0] != "factory/test/plant-a/press-01/command" {
		t.Fatalf("unexpected publish calls: %v", publisher.topics)
	}

	ackRaw := []byte(`{"command_id":"` + command.ID + `","device_id":"press-01","status":"EXECUTED","reason":"started","device_status":"RUNNING"}`)
	if err := commandsService.HandleAck(ctx, "press-01", ackRaw, now); err != nil {
		t.Fatalf("handle ack: %v", err)
	}
	stored, err := commandsService.Get(ctx, command.ID)
	if err != nil {
		t.Fatalf("get command: %v", err)
	}
	if stored.Status != "executed" || stored.State == nil || *stored.State != "RUNNING" || stored.AckedAt == nil {
		t.Fatalf("unexpected command after ack: %+v", stored)
	}

	rejectRaw := []byte(`{"command_id":"` + command.ID + `","device_id":"press-01","status":"REJECTED","reason":"late","device_status":"IDLE"}`)
	if err := commandsService.HandleAck(ctx, "press-01", rejectRaw, now.Add(time.Second)); err != nil {
		t.Fatalf("handle duplicate ack: %v", err)
	}
	stored, err = commandsService.Get(ctx, command.ID)
	if err != nil {
		t.Fatalf("get command after duplicate ack: %v", err)
	}
	if stored.Status != "executed" {
		t.Fatalf("duplicate ack changed terminal command status to %s", stored.Status)
	}

	if _, err := commandsService.Create(ctx, "press-01", commands.CreateRequest{Command: "OPEN"}); !errors.Is(err, commands.ErrInvalidCommand) {
		t.Fatalf("invalid command error = %v, want ErrInvalidCommand", err)
	}

	if _, err := pool.Exec(ctx, `UPDATE machines SET last_seen_at = $1 WHERE id = 'press-01'`,
		now.Add(-20*time.Second)); err != nil {
		t.Fatalf("age machine: %v", err)
	}
	stale, err := machinesService.MarkStaleOffline(ctx, now.Add(-15*time.Second))
	if err != nil {
		t.Fatalf("mark stale offline: %v", err)
	}
	if len(stale) != 1 || stale[0].Online {
		t.Fatalf("unexpected stale machines: %+v", stale)
	}
	if _, err := commandsService.Create(ctx, "press-01", commands.CreateRequest{Command: "START"}); !errors.Is(err, commands.ErrMachineOffline) {
		t.Fatalf("offline command error = %v, want ErrMachineOffline", err)
	}

	onlineMachine, changed, err := machinesService.SetAvailability(ctx, "plant-a", "press-01", true, now)
	if err != nil {
		t.Fatalf("set availability online: %v", err)
	}
	if !changed || !onlineMachine.Online {
		t.Fatalf("expected availability transition to online, got changed=%v machine=%+v", changed, onlineMachine)
	}
	_, changed, err = machinesService.SetAvailability(ctx, "plant-a", "press-01", true, now.Add(time.Second))
	if err != nil {
		t.Fatalf("set availability online again: %v", err)
	}
	if changed {
		t.Fatalf("repeated online availability should not report a change")
	}
	offlineMachine, changed, err := machinesService.SetAvailability(ctx, "plant-a", "press-01", false, now.Add(2*time.Second))
	if err != nil {
		t.Fatalf("set availability offline: %v", err)
	}
	if !changed || offlineMachine.Online {
		t.Fatalf("expected availability transition to offline, got changed=%v machine=%+v", changed, offlineMachine)
	}
}
