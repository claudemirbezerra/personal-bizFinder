package cmd_test

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/claudemirbezera/business-bizfinder/cmd"
	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/gofiber/fiber/v2"
	"github.com/google/go-cmp/cmp"
)

type handlerHttpTest struct {
	about                string
	handlerPath          string
	method               string
	expectedStatusCode   int
	expectedResponseBody string
}

var defaultHandlers = []handlerHttpTest{
	{
		about:                "Health check endpoint",
		handlerPath:          cmd.HealthHandlerPath,
		method:               http.MethodGet,
		expectedStatusCode:   http.StatusOK,
		expectedResponseBody: "OK",
	},
}

func TestDefaultHandler(t *testing.T) {
	app := cmd.CreateApp()

	for _, test := range defaultHandlers {
		t.Log(test.about)

		r := httptest.NewRequest(test.method, test.handlerPath, nil)

		resp, err := app.Test(r)
		if err != nil {
			t.Errorf("Error making request to %s: %v", test.handlerPath, err)
			return
		}

		bb, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Errorf("Error reading response body from %s: %v", test.handlerPath, err)
			return
		}

		b := string(bb)
		if resp.StatusCode != test.expectedStatusCode {
			t.Errorf("Expected status code %d, got %d for %s", test.expectedStatusCode, resp.StatusCode, test.handlerPath)
		}

		if diff := cmp.Diff(test.expectedResponseBody, b); diff != "" {
			t.Errorf("Response body mismatch for %s (-want +got):\n%s", test.handlerPath, diff)
		}
	}
}

// CreateApp has no Postgres pool: /health stays up; /ready must report not ready (FR-013 / FR-013b).
func TestHealthAndReadyWithoutDB(t *testing.T) {
	// common.GetEnv reads an in-memory map; SetEnv keeps the unreachable target stable.
	prev := map[string]string{
		"DATABASE_URL":                common.GetEnv("DATABASE_URL"),
		"DB_HOST_POSTGRES_WRITE":      common.GetEnv("DB_HOST_POSTGRES_WRITE"),
		"DB_HOST_POSTGRES_READ":       common.GetEnv("DB_HOST_POSTGRES_READ"),
		"DB_PORT_POSTGRES":            common.GetEnv("DB_PORT_POSTGRES"),
		"DB_TIMEOUT_SECONDS_POSTGRES": common.GetEnv("DB_TIMEOUT_SECONDS_POSTGRES"),
	}
	t.Cleanup(func() {
		for k, v := range prev {
			common.SetEnv(k, v)
		}
	})
	common.SetEnv("DATABASE_URL", "")
	common.SetEnv("DB_HOST_POSTGRES_WRITE", "127.0.0.1")
	common.SetEnv("DB_HOST_POSTGRES_READ", "127.0.0.1")
	common.SetEnv("DB_PORT_POSTGRES", "1")
	common.SetEnv("DB_TIMEOUT_SECONDS_POSTGRES", "1")

	app := cmd.CreateApp()

	healthResp, err := app.Test(httptest.NewRequest(http.MethodGet, cmd.HealthHandlerPath, nil))
	if err != nil {
		t.Fatalf("request health: %v", err)
	}
	defer healthResp.Body.Close()
	if healthResp.StatusCode != http.StatusOK {
		t.Fatalf("health status = %d, want %d", healthResp.StatusCode, http.StatusOK)
	}
	healthBody, err := io.ReadAll(healthResp.Body)
	if err != nil {
		t.Fatalf("read health body: %v", err)
	}
	if diff := cmp.Diff("OK", string(healthBody)); diff != "" {
		t.Fatalf("health body mismatch (-want +got):\n%s", diff)
	}

	readyResp, err := app.Test(httptest.NewRequest(http.MethodGet, cmd.ReadyHandlerPath, nil))
	if err != nil {
		t.Fatalf("request ready: %v", err)
	}
	defer readyResp.Body.Close()
	if readyResp.StatusCode == http.StatusOK {
		t.Fatalf("ready status = %d, want non-ready while DB pool is unavailable", readyResp.StatusCode)
	}
	if readyResp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("ready status = %d, want %d", readyResp.StatusCode, http.StatusServiceUnavailable)
	}
}

func TestHealthRequestLog(t *testing.T) {
	t.Run("empty pod name", func(t *testing.T) {
		t.Setenv("POD_NAME", "")
		body, header, logText := getHealth(t)

		if diff := cmp.Diff("OK", body); diff != "" {
			t.Fatalf("body mismatch (-want +got):\n%s", diff)
		}
		if !strings.Contains(logText, "msg=request") || !strings.Contains(logText, "path=/health") {
			t.Fatalf("log = %q, want message request and path /health", logText)
		}
		if strings.Contains(logText, "pod=") {
			t.Fatalf("empty POD_NAME logged a pod field: %s", logText)
		}
		if strings.Contains(body, logText) || strings.Contains(body, "pod=") {
			t.Fatalf("response body contains the log line: %q", body)
		}
		assertNoPodInHeader(t, header, "")
	})

	t.Run("pod name stays out of the response", func(t *testing.T) {
		const podName = "business-pod-a"
		t.Setenv("POD_NAME", podName)
		body, header, logText := getHealth(t)

		if diff := cmp.Diff("OK", body); diff != "" {
			t.Fatalf("body mismatch (-want +got):\n%s", diff)
		}
		if !strings.Contains(logText, "pod="+podName) {
			t.Fatalf("log = %q, want pod=%s", logText, podName)
		}
		if strings.Contains(body, podName) || strings.Contains(body, logText) {
			t.Fatalf("response body contains the pod name or the log line: %q", body)
		}
		assertNoPodInHeader(t, header, podName)
	})
}

func TestRequestLogStatus(t *testing.T) {
	t.Setenv("POD_NAME", "")

	t.Run("not found", func(t *testing.T) {
		status, logText := logStatus(t, nil, "/missing")
		if status != http.StatusNotFound || !strings.Contains(logText, "status=404") || strings.Contains(logText, "status=200") {
			t.Fatalf("status = %d, log = %q, want 404", status, logText)
		}
	})

	t.Run("explicit status", func(t *testing.T) {
		status, logText := logStatus(t, func(app *fiber.App) {
			app.Get("/created", func(c *fiber.Ctx) error {
				return c.SendStatus(http.StatusCreated)
			})
		}, "/created")
		if status != http.StatusCreated || !strings.Contains(logText, "status=201") {
			t.Fatalf("status = %d, log = %q, want 201", status, logText)
		}
	})

	t.Run("plain error", func(t *testing.T) {
		status, logText := logStatus(t, func(app *fiber.App) {
			app.Get("/boom", func(c *fiber.Ctx) error {
				return errors.New("boom")
			})
		}, "/boom")
		if status != http.StatusInternalServerError || !strings.Contains(logText, "status=500") || strings.Contains(logText, "status=200") {
			t.Fatalf("status = %d, log = %q, want 500", status, logText)
		}
	})
}

func logStatus(t *testing.T, setup func(*fiber.App), path string) (int, string) {
	t.Helper()

	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	app := cmd.CreateApp()
	if setup != nil {
		setup(app)
	}
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, path, nil))
	if err != nil {
		t.Fatalf("request %s: %v", path, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode, buf.String()
}

func getHealth(t *testing.T) (body string, header http.Header, logText string) {
	t.Helper()

	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelInfo})))
	t.Cleanup(func() { slog.SetDefault(previous) })

	app := cmd.CreateApp()
	resp, err := app.Test(httptest.NewRequest(http.MethodGet, cmd.HealthHandlerPath, nil))
	if err != nil {
		t.Fatalf("request health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want %d", resp.StatusCode, http.StatusOK)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	return string(raw), resp.Header, buf.String()
}

func assertNoPodInHeader(t *testing.T, header http.Header, podName string) {
	t.Helper()
	for key, values := range header {
		if strings.EqualFold(key, "pod") {
			t.Fatalf("response header %s exposes a pod field", key)
		}
		for _, value := range values {
			if podName != "" && strings.Contains(value, podName) {
				t.Fatalf("response header %s contains the pod name %q", key, podName)
			}
		}
	}
}

func TestHTTPMetricsOnHealth(t *testing.T) {
	app := cmd.CreateApp()
	healthResp, err := app.Test(httptest.NewRequest(http.MethodGet, cmd.HealthHandlerPath, nil))
	if err != nil {
		t.Fatalf("request health: %v", err)
	}
	healthResp.Body.Close()

	metricsResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if err != nil {
		t.Fatalf("request metrics: %v", err)
	}
	defer metricsResp.Body.Close()
	body, err := io.ReadAll(metricsResp.Body)
	if err != nil {
		t.Fatalf("read metrics: %v", err)
	}
	text := string(body)
	if !strings.Contains(text, "http_requests_total") {
		t.Fatalf("metrics missing http_requests_total: %s", text)
	}
	if !strings.Contains(text, "http_request_duration_seconds") {
		t.Fatalf("metrics missing http_request_duration_seconds: %s", text)
	}
}

func TestSwaggerDocs(t *testing.T) {
	app := cmd.CreateApp()

	docReq := httptest.NewRequest(http.MethodGet, "/swagger/doc.json", nil)
	docResp, err := app.Test(docReq)
	if err != nil {
		t.Fatalf("requesting swagger spec: %v", err)
	}
	defer docResp.Body.Close()

	if docResp.StatusCode != http.StatusOK {
		t.Fatalf("swagger spec status = %d, want %d", docResp.StatusCode, http.StatusOK)
	}

	spec, err := io.ReadAll(docResp.Body)
	if err != nil {
		t.Fatalf("reading swagger spec: %v", err)
	}
	if !strings.Contains(string(spec), `"/businesses"`) {
		t.Fatalf("swagger spec does not document /businesses: %s", spec)
	}
	if !strings.Contains(string(spec), `"/businesses/search"`) {
		t.Fatalf("swagger spec does not document /businesses/search: %s", spec)
	}

	uiReq := httptest.NewRequest(http.MethodGet, "/swagger/index.html", nil)
	uiResp, err := app.Test(uiReq)
	if err != nil {
		t.Fatalf("requesting swagger ui: %v", err)
	}
	defer uiResp.Body.Close()

	if uiResp.StatusCode != http.StatusOK {
		t.Fatalf("swagger ui status = %d, want %d", uiResp.StatusCode, http.StatusOK)
	}

	for _, path := range []string{"/", "/swagger"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		resp, err := app.Test(req)
		if err != nil {
			t.Fatalf("requesting %s: %v", path, err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusMovedPermanently {
			t.Fatalf("%s status = %d, want %d", path, resp.StatusCode, http.StatusMovedPermanently)
		}
		if loc := resp.Header.Get("Location"); loc != "/swagger/index.html" {
			t.Fatalf("%s location = %q, want /swagger/index.html", path, loc)
		}
	}
}
