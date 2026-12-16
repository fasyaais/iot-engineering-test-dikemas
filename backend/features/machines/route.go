package machines

import "github.com/gofiber/fiber/v2"

func RegisterRoutes(api fiber.Router, h *Handler) {
	api.Get("/machines", h.List)
	api.Get("/machines/:id", h.Get)
}
