package commands

import "github.com/gofiber/fiber/v2"

func RegisterRoutes(api fiber.Router, h *Handler) {
	api.Get("/machines/:id/commands", h.ListByMachine)
	api.Post("/machines/:id/commands", h.Create)
	api.Get("/commands/:id", h.Get)
}
