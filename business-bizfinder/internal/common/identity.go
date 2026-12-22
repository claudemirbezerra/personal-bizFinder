package common

import (
	"net/http"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
)

const (
	userIDHeader   = "X-User-Id"
	userIDLocalKey = "user_id"
)

// RequireUserIDOnWrites refuses POST, PUT, PATCH and DELETE that do not carry a
// UUID X-User-Id, before any handler runs. The gateway sets the header from the
// validated token subject; the service never parses the token. It keys on the
// method, not on a route list, so a write route added later is covered too.
func RequireUserIDOnWrites(c *fiber.Ctx) error {
	switch c.Method() {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return c.Next()
	}

	raw := strings.TrimSpace(c.Get(userIDHeader))
	if raw == "" {
		return Unauthorized(c, "X-User-Id header is required")
	}
	id, err := uuid.Parse(raw)
	if err != nil {
		return Unauthorized(c, "X-User-Id is invalid")
	}
	c.Locals(userIDLocalKey, id.String())
	return c.Next()
}

// UserID returns the canonical caller UUID stored by RequireUserIDOnWrites, or
// an empty string on a request that did not pass through it with a write method.
func UserID(c *fiber.Ctx) string {
	id, _ := c.Locals(userIDLocalKey).(string)
	return id
}
