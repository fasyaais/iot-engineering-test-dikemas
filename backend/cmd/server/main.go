package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"iotbackend/config"
	"iotbackend/database"
	"iotbackend/features/commands"
	"iotbackend/features/events"
	"iotbackend/features/health"
	"iotbackend/features/machines"
	"iotbackend/features/realtime"
	"iotbackend/features/telemetry"
	"iotbackend/middleware"
	"iotbackend/mqtt"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	cfg := config.Load()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	pool, err := connectDatabase(runCtx, cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("database unavailable: %v", err)
	}
	defer pool.Close()

	if err := database.Migrate(runCtx, pool); err != nil {
		log.Fatalf("database migration failed: %v", err)
	}

	hub := realtime.NewHub()
	machinesService := machines.NewService(machines.NewRepository(pool))
	telemetryService := telemetry.NewService(telemetry.NewRepository(pool), machinesService, hub)
	eventsService := events.NewService(events.NewRepository(pool), machinesService, hub)

	var commandsService *commands.Service
	mqttClient := mqtt.NewClient(cfg, func(topic string, payload []byte) {
		handleMessage(runCtx, cfg, topic, payload, telemetryService, eventsService, commandsService)
	})
	commandsService = commands.NewService(commands.NewRepository(pool), machinesService, mqttClient,
		cfg.MQTTTopicRoot, cfg.CommandTTL, hub)

	mqttClient.Start(runCtx)
	go machines.RunOfflineSweeper(runCtx, machinesService, eventsService, hub, cfg.OfflineAfter, 2*time.Second)

	app := fiber.New(fiber.Config{
		AppName:               "Factory Monitor Backend",
		DisableStartupMessage: true,
		ReadTimeout:           10 * time.Second,
		WriteTimeout:          10 * time.Second,
	})
	app.Use(recover.New())
	app.Use(middleware.RequestID())
	app.Use(logger.New())

	api := app.Group("/api")
	health.RegisterRoutes(api, health.NewHandler(health.NewService(pool, mqttClient)))
	machines.RegisterRoutes(api, machines.NewHandler(machinesService))
	telemetry.RegisterRoutes(api, telemetry.NewHandler(telemetryService))
	events.RegisterRoutes(api, events.NewHandler(eventsService))
	commands.RegisterRoutes(api, commands.NewHandler(commandsService))
	realtime.RegisterRoutes(api, realtime.NewHandler(hub, func(ctx context.Context, machineID string) (any, error) {
		return buildSnapshot(ctx, machineID, machinesService, telemetryService, eventsService, commandsService)
	}))

	if _, err := os.Stat(cfg.DashboardDir); err == nil {
		app.Static("/", cfg.DashboardDir)
	}

	serverErrors := make(chan error, 1)
	go func() {
		serverErrors <- app.Listen(":" + cfg.Port)
	}()
	log.Printf("backend listening on :%s (mqtt=%s, topicRoot=%s)", cfg.Port, cfg.MQTTURL, cfg.MQTTTopicRoot)

	select {
	case <-ctx.Done():
		log.Printf("shutdown signal received")
		if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
			log.Printf("http shutdown error: %v", err)
		}
	case err := <-serverErrors:
		if err != nil && !errors.Is(err, fiber.ErrServiceUnavailable) {
			log.Printf("http server error: %v", err)
		}
		cancel()
	}

	mqttClient.Close()
}

func connectDatabase(ctx context.Context, url string) (*pgxpool.Pool, error) {
	var lastErr error
	for attempt := 1; attempt <= 30; attempt++ {
		pool, err := database.Connect(ctx, url)
		if err == nil {
			return pool, nil
		}
		lastErr = err
		log.Printf("database connect attempt %d/30 failed: %v", attempt, err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
	return nil, lastErr
}

func handleMessage(ctx context.Context, cfg config.Config, topic string, payload []byte,
	telemetryService *telemetry.Service, eventsService *events.Service, commandsService *commands.Service) {
	site, machineID, kind, ok := mqtt.ParseTopic(cfg.MQTTTopicRoot, topic)
	if !ok {
		log.Printf("ignoring topic outside root: %s", topic)
		return
	}
	now := time.Now().UTC()

	switch kind {
	case "telemetry":
		if err := telemetryService.HandleMQTT(ctx, site, machineID, payload, now); err != nil {
			log.Printf("telemetry ingest error machine=%s: %v", machineID, err)
		}
	case "event":
		if err := eventsService.HandleMQTT(ctx, site, machineID, payload, now); err != nil {
			log.Printf("event ingest error machine=%s: %v", machineID, err)
		}
	case "ack":
		if err := commandsService.HandleMQTT(ctx, machineID, payload, now); err != nil {
			log.Printf("command ack error machine=%s: %v", machineID, err)
		}
	case "availability":
		if err := eventsService.HandleAvailabilityMQTT(ctx, site, machineID, payload, now); err != nil {
			log.Printf("availability update error machine=%s: %v", machineID, err)
		}
	}
}
