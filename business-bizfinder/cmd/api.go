package cmd

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/claudemirbezera/business-bizfinder/docs"
	"github.com/claudemirbezera/business-bizfinder/internal/business"
	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/repository/postgres"
	"github.com/gofiber/adaptor/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/pprof"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/gofiber/swagger"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

var apiCmd = &cobra.Command{
	Use:   "api",
	Short: "Start the Business Bizfinder API server",
	Long:  `Start the Business Bizfinder API server to handle incoming requests and provide business information and reviews.`,
	RunE:  apiExecute,
}

func apiExecute(cmd *cobra.Command, args []string) error {
	return startHttp()
}

func init() {
	rootCmd.AddCommand(apiCmd)
}

const (
	HealthHandlerPath = "/health"
	ReadyHandlerPath  = "/ready"
)

var corsConfig = cors.Config{
	AllowOrigins: "https://*.swagger.io, https://*.swaggerhub.com, http://localhost:3000, http://localhost:8080",
	AllowMethods: "GET,POST,PUT,DELETE,OPTIONS",
}

func startHttp() error {
	configureLogger()

	traceShutdown, err := initTracing(context.Background())
	if err != nil {
		slog.Warn("tracing init failed; continuing without OTLP export", "err", err)
		traceShutdown = func(context.Context) error { return nil }
	}

	// Do not block listen on Postgres; /ready and DB paths acquire the pool lazily (FR-013b).
	app := CreateApp()
	addr := listenAddr()

	subscribeShutdown(func(ctx context.Context) error {
		slog.Info("http server listening", "addr", addr)
		return app.Listen(addr)
	}, func(ctx context.Context) error {
		shutdownErr := app.Shutdown()
		_ = traceShutdown(ctx)
		return shutdownErr
	})

	return nil
}

func HealthHandler(c *fiber.Ctx) error {
	return c.SendStatus(fiber.StatusOK)
}

func ReadyHandler(c *fiber.Ctx) error {
	ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
	defer cancel()
	if err := postgres.Ready(ctx); err != nil {
		return c.Status(fiber.StatusServiceUnavailable).SendString("not ready")
	}
	return c.SendStatus(fiber.StatusOK)
}

func requestLog(c *fiber.Ctx) error {
	start := time.Now()
	requestID := strings.TrimSpace(c.Get("X-Request-Id"))
	if requestID == "" {
		requestID = uuid.NewString()
	}
	c.Locals("request_id", requestID)

	err := c.Next()

	args := []any{
		"request_id", requestID,
		"method", c.Method(),
		"path", c.Path(),
		"status", requestStatus(c, err),
		"latency_ms", int(time.Since(start).Milliseconds()),
	}
	if userID := strings.TrimSpace(c.Get("X-User-Id")); userID != "" {
		args = append(args, "user_id", userID)
	}
	if pod := os.Getenv("POD_NAME"); pod != "" {
		args = append(args, "pod", pod)
	}
	slog.Info("request", args...)
	return err
}

// Fiber runs its error handler only after this middleware returns. That handler
// replaces the status from the error, so a returned error is not status 200.
func requestStatus(c *fiber.Ctx, err error) int {
	if err == nil {
		return c.Response().StatusCode()
	}
	var fiberErr *fiber.Error
	if errors.As(err, &fiberErr) {
		return fiberErr.Code
	}
	return fiber.StatusInternalServerError
}

func CreateApp() *fiber.App {
	app := fiber.New(fiber.Config{
		ReadTimeout:           common.GetEnvDurationSeconds("HTTP_READ_TIMEOUT"),
		WriteTimeout:          common.GetEnvDurationSeconds("HTTP_WRITE_TIMEOUT"),
		DisableStartupMessage: true,
	})

	app.Use(requestLog)
	app.Use(otelHTTP)
	app.Use(httpMetrics)
	app.Use(cors.New(corsConfig))

	if common.GetEnvBool("ENABLE_GO_PROFILING") {
		app.Use(pprof.New())
	}

	app.Use(compress.New())
	app.Use(recover.New())
	app.Use(common.RequireUserIDOnWrites)

	app.Get("/metrics", adaptor.HTTPHandler(promhttp.Handler()))
	app.Get(HealthHandlerPath, HealthHandler)
	app.Get(ReadyHandlerPath, ReadyHandler)

	// business handlers — /businesses/search before /businesses/:id
	app.Get(business.GetBusinessesHandlerPath, business.GetBusinesses)
	app.Get(business.SearchBusinessesHandlerPath, business.SearchBusinesses)
	app.Get(business.GetBusinessByIdHandlerPath, business.GetBusinessById)
	app.Post(business.PostBusinessHandlerPath, business.PostBusiness)

	docs.SwaggerInfo.Host = common.GetEnv("SWAGGER_HOST")
	app.Get("/swagger", func(c *fiber.Ctx) error {
		return c.Redirect("/swagger/index.html", fiber.StatusMovedPermanently)
	})
	app.Get("/swagger/*", swagger.HandlerDefault)
	app.Get("/", func(c *fiber.Ctx) error {
		return c.Redirect("/swagger/index.html", fiber.StatusMovedPermanently)
	})

	return app
}

func subscribeShutdown(start, stop func(ctx context.Context) error) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		c := make(chan os.Signal, 1)
		signal.Notify(c, os.Interrupt, syscall.SIGTERM)

		<-c
		cancel()
	}()

	g, gCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		return start(ctx)
	})
	g.Go(func() error {
		<-gCtx.Done()
		return stop(ctx)
	})

	if err := g.Wait(); err != nil {
		slog.Error("http server stopped", "err", err)
	}
}

func listenAddr() string {
	port := strings.TrimSpace(common.GetEnv("HTTP_PORT"))
	if port == "" {
		port = "8080"
	}
	if strings.HasPrefix(port, ":") {
		return port
	}
	return ":" + port
}

func configureLogger() {
	level := slog.LevelInfo
	switch strings.ToLower(strings.TrimSpace(common.GetEnv("LOG_LEVEL"))) {
	case "debug":
		level = slog.LevelDebug
	case "warn", "warning":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
}
