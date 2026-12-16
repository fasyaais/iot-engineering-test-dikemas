package health

import "github.com/gofiber/fiber/v2"

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Status(c *fiber.Ctx) error {
	status := h.service.Check(c.UserContext())
	code := fiber.StatusOK
	if !status.Database {
		code = fiber.StatusServiceUnavailable
	}
	return c.Status(code).JSON(status)
}
