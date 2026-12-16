package commands

import (
	"errors"
	"strconv"

	"iotbackend/features/machines"

	"github.com/gofiber/fiber/v2"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(c *fiber.Ctx) error {
	var request CreateRequest
	if err := c.BodyParser(&request); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_body"})
	}
	command, err := h.service.Create(c.UserContext(), c.Params("id"), request)
	switch {
	case errors.Is(err, machines.ErrNotFound):
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "machine_not_found"})
	case errors.Is(err, ErrInvalidCommand):
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_command"})
	case errors.Is(err, ErrMachineOffline):
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "machine_offline"})
	case errors.Is(err, ErrPublish):
		return c.Status(fiber.StatusBadGateway).JSON(fiber.Map{"error": "publish_failed"})
	case err != nil:
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "create_command_failed"})
	}
	return c.Status(fiber.StatusAccepted).JSON(command)
}

func (h *Handler) Get(c *fiber.Ctx) error {
	command, err := h.service.Get(c.UserContext(), c.Params("id"))
	if errors.Is(err, ErrNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "command_not_found"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "get_command_failed"})
	}
	return c.JSON(command)
}

func (h *Handler) ListByMachine(c *fiber.Ctx) error {
	limit := 20
	if raw := c.Query("limit"); raw != "" {
		parsed, err := strconv.Atoi(raw)
		if err != nil || parsed <= 0 {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "invalid_limit"})
		}
		limit = parsed
	}
	items, err := h.service.ListByMachine(c.UserContext(), c.Params("id"), limit)
	if errors.Is(err, machines.ErrNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "machine_not_found"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "list_commands_failed"})
	}
	return c.JSON(items)
}
