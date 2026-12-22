package common

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"
)

const (
	testUserUUID      = "3f2b8c1e-5d4a-4b6f-9a7e-1c2d3e4f5a6b"
	testUserUUIDUpper = "3F2B8C1E-5D4A-4B6F-9A7E-1C2D3E4F5A6B"
)

func newIdentityApp(called *bool, seen *string) *fiber.App {
	app := fiber.New()
	app.Use(RequireUserIDOnWrites)
	app.All("/*", func(c *fiber.Ctx) error {
		*called = true
		*seen = UserID(c)
		return c.SendStatus(http.StatusNoContent)
	})
	return app
}

func TestRequireUserIDOnWrites(t *testing.T) {
	const required = `{"message":"X-User-Id header is required"}`
	const invalid = `{"message":"X-User-Id is invalid"}`

	writes := []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}
	reads := []string{http.MethodGet, http.MethodHead, http.MethodOptions}

	headers := []struct {
		name       string
		set        bool
		value      string
		wantStatus int
		wantBody   string
		wantUserID string
	}{
		{name: "absent", wantStatus: http.StatusUnauthorized, wantBody: required},
		{name: "blank", set: true, value: "   ", wantStatus: http.StatusUnauthorized, wantBody: required},
		{name: "numeric", set: true, value: "1", wantStatus: http.StatusUnauthorized, wantBody: invalid},
		{name: "garbage", set: true, value: "abc", wantStatus: http.StatusUnauthorized, wantBody: invalid},
		{name: "valid lower-case", set: true, value: testUserUUID, wantStatus: http.StatusNoContent, wantUserID: testUserUUID},
		{name: "valid upper-case", set: true, value: testUserUUIDUpper, wantStatus: http.StatusNoContent, wantUserID: testUserUUID},
	}

	for _, method := range writes {
		for _, tc := range headers {
			t.Run(method+" "+tc.name, func(t *testing.T) {
				var called bool
				var seen string
				app := newIdentityApp(&called, &seen)

				req := httptest.NewRequest(method, "/anything", nil)
				if tc.set {
					req.Header.Set("X-User-Id", tc.value)
				}
				resp, err := app.Test(req)
				if err != nil {
					t.Fatalf("request: %v", err)
				}
				defer resp.Body.Close()

				if resp.StatusCode != tc.wantStatus {
					t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
				}
				body, _ := io.ReadAll(resp.Body)
				if tc.wantStatus == http.StatusUnauthorized {
					if called {
						t.Fatal("next handler ran on a 401")
					}
					if got := strings.TrimSpace(string(body)); got != tc.wantBody {
						t.Fatalf("body = %q, want %q", got, tc.wantBody)
					}
					return
				}
				if !called {
					t.Fatal("next handler was not called for a valid UUID")
				}
				if seen != tc.wantUserID {
					t.Fatalf("UserID(c) = %q, want %q", seen, tc.wantUserID)
				}
			})
		}
	}

	for _, method := range reads {
		for _, tc := range headers {
			t.Run(method+" "+tc.name, func(t *testing.T) {
				var called bool
				var seen string
				app := newIdentityApp(&called, &seen)

				req := httptest.NewRequest(method, "/anything", nil)
				if tc.set {
					req.Header.Set("X-User-Id", tc.value)
				}
				resp, err := app.Test(req)
				if err != nil {
					t.Fatalf("request: %v", err)
				}
				defer resp.Body.Close()

				if resp.StatusCode == http.StatusUnauthorized {
					t.Fatalf("%s must never be refused for the header, got 401", method)
				}
				if !called {
					t.Fatal("next handler was not called on a safe method")
				}
			})
		}
	}
}
