package cmd

import (
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	httpRequests = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Domain HTTP requests handled by the service.",
		},
		[]string{"method", "path", "status"},
	)
	httpDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "Domain HTTP request duration in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "path"},
	)
)

// httpMetrics records RED signals for domain HTTP traffic (Fiber, not chi).
func httpMetrics(c *fiber.Ctx) error {
	start := time.Now()
	err := c.Next()

	path := c.Route().Path
	if path == "" {
		path = "unmatched"
	}
	status := requestStatus(c, err)
	httpRequests.WithLabelValues(c.Method(), path, strconv.Itoa(status)).Inc()
	httpDuration.WithLabelValues(c.Method(), path).Observe(time.Since(start).Seconds())
	return err
}
