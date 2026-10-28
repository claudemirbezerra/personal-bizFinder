package common

import (
	"encoding/json"
	"net/http"

	"github.com/gofiber/fiber/v2"
)

// DefaultResponse is the JSON body returned for request errors.
type DefaultResponse struct {
	Message string `json:"message"`
	Code    string `json:"code,omitempty"`
}

func writeResponse(c *fiber.Ctx, statusCode int, body interface{}) error {
	c.Context().SetContentType("application/json")
	if body == nil {
		c.Status(statusCode)
		return nil
	}

	bytes, err := json.Marshal(body)
	if err != nil {
		c.Context().Response.SetBodyRaw([]byte(err.Error()))
		c.Status(fiber.StatusInternalServerError)
		return err
	}
	c.Context().Response.SetBodyRaw(bytes)
	return c.SendStatus(statusCode)
}

func writeDefaultResponse(c *fiber.Ctx, statusCode int, message, code string) error {
	return writeResponse(c, statusCode, DefaultResponse{
		Message: message,
		Code:    code,
	})
}

func WriteJSONResponse(c *fiber.Ctx, statusCode int, body interface{}) error {
	return writeResponse(c, statusCode, body)
}

func BadRequest(c *fiber.Ctx, message string) error {
	return writeDefaultResponse(c, fiber.StatusBadRequest, message, "")
}

func InternalServerError(c *fiber.Ctx, message string) error {
	return writeDefaultResponse(c, fiber.StatusInternalServerError, message, "")
}

func InternalServerErrorWithCode(c *fiber.Ctx, message, code string) error {
	return writeDefaultResponse(c, fiber.StatusInternalServerError, message, code)
}

func NotFound(c *fiber.Ctx) error {
	c.Set("X-Content-Type-Options", "nosniff")
	c.Status(http.StatusNotFound)
	return nil
}

func Unauthorized(c *fiber.Ctx, message string) error {
	return writeDefaultResponse(c, fiber.StatusUnauthorized, message, "")
}

func Conflict(c *fiber.Ctx, message string) error {
	return writeDefaultResponse(c, fiber.StatusConflict, message, "")
}
