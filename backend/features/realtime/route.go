package realtime

import "github.com/gofiber/fiber/v2"

func RegisterRoutes(api fiber.Router, h *Handler) {
	api.Get("/ws", h.WebSocket())
}
