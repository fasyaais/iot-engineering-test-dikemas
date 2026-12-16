package events

import "github.com/gofiber/fiber/v2"

func RegisterRoutes(api fiber.Router, h *Handler) {
	api.Get("/machines/:id/events", h.List)
}
