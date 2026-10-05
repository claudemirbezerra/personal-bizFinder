package cmd

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"

	"github.com/claudemirbezera/business-yelp/internal/business"
	"github.com/claudemirbezera/business-yelp/internal/common"
	"github.com/claudemirbezera/business-yelp/internal/repository/postgres"
	"github.com/gofiber/adaptor/v2"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/compress"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/gofiber/fiber/v2/middleware/pprof"
	"github.com/gofiber/fiber/v2/middleware/recover"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/spf13/cobra"
	"golang.org/x/sync/errgroup"
)

var apiCmd = &cobra.Command{
	Use:   "api",
	Short: "Start the Business Yelp API server",
	Long:  `Start the Business Yelp API server to handle incoming requests and provide business information and reviews.`,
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
)

var corsConfig = cors.Config{
	AllowOrigins: "https://*.swagger.io, https://*.swaggerhub.com, http://localhost:3000, http://localhost:8080",
	AllowMethods: "GET,POST,PUT,DELETE,OPTIONS",
}

func startHttp() error {
	// TODO ddTrace no futuro
	err := postgres.Setup()
	if err != nil {
		return err
	}

	app := CreateApp()

	subscribeShutdown(func(ctx context.Context) error {
		return app.Listen(":8080")
	}, func(ctx context.Context) error {
		return app.Shutdown()
	})

	return nil
}

func HealthHandler(c *fiber.Ctx) error {
	return c.SendStatus(fiber.StatusOK)
}

func CreateApp() *fiber.App {
	app := fiber.New(fiber.Config{
		ReadTimeout:           common.GetEnvDurationSeconds("HTTP_READ_TIMEOUT"),
		WriteTimeout:          common.GetEnvDurationSeconds("HTTP_WRITE_TIMEOUT"),
		DisableStartupMessage: true,
	})

	app.Use(cors.New(corsConfig))

	if common.GetEnvBool("ENABLE_GO_PROFILING") {
		app.Use(pprof.New())
	}

	// TODO Add dd trace depois

	app.Use(compress.New())
	app.Use(recover.New())

	app.Get("/metrics", adaptor.HTTPHandler(promhttp.Handler()))
	app.Get(HealthHandlerPath, HealthHandler)

	// business handlers
	app.Get(business.GetBusinessesHandlerPath, business.GetBusinesses)
	app.Get(business.GetBusinessByIdHandlerPath, business.GetBusinessById)
	app.Post(business.PostBusinessHandlerPath, business.PostBusiness)

	url := common.GetEnv("SWAGGER_URL")
	redirectSwaggerFunc := adaptor.HTTPHandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, url, http.StatusMovedPermanently)
	})

	// TODO Add swagger docs depois
	app.Get("/swagger", redirectSwaggerFunc)
	app.Get("/docs/swagger.json", redirectSwaggerFunc)
	app.Get("/docs/", redirectSwaggerFunc)
	app.Get("/docs/swagger/index.html", redirectSwaggerFunc)
	app.Get("/", redirectSwaggerFunc)

	app.Get("/docs/swagger/swagger.json", adaptor.HTTPHandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.ServeFile(w, r, "./docs/swagger/swaggger.json")
	}))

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
		// TODO implementar logger
		//logger.Errorf(context.Background(), "exit reason: %v", err)
		log.Println("exit reason: ", err)
	}
}
