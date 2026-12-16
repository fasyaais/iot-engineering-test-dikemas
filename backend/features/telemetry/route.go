package telemetry

import "github.com/gofiber/fiber/v2"

func RegisterRoutes(api fiber.Router, h *Handler) {
	api.Get("/machines/:id/telemetry", h.History)
}
