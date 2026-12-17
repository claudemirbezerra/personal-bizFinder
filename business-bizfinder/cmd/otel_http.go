package cmd

import (
	"strconv"

	"github.com/gofiber/fiber/v2"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
)

type fiberCarrier struct {
	c *fiber.Ctx
}

func (f fiberCarrier) Get(key string) string { return f.c.Get(key) }
func (f fiberCarrier) Set(key, val string)  { f.c.Set(key, val) }
func (f fiberCarrier) Keys() []string {
	keys := make([]string, 0, len(f.c.GetReqHeaders()))
	for k := range f.c.GetReqHeaders() {
		keys = append(keys, k)
	}
	return keys
}

// otelHTTP starts an AlwaysSample-compatible server span and sets request_id.
func otelHTTP(c *fiber.Ctx) error {
	propagator := otel.GetTextMapPropagator()
	ctx := propagator.Extract(c.UserContext(), fiberCarrier{c: c})

	ctx, span := otel.Tracer("business-bizfinder").Start(ctx, c.Method()+" "+c.Path(),
		trace.WithSpanKind(trace.SpanKindServer),
		trace.WithAttributes(
			semconv.HTTPRequestMethodKey.String(c.Method()),
			semconv.URLPath(c.Path()),
		),
	)
	defer span.End()

	if id, ok := c.Locals("request_id").(string); ok && id != "" {
		span.SetAttributes(attribute.String("request_id", id))
	}
	c.SetUserContext(ctx)

	err := c.Next()
	if route := c.Route(); route != nil && route.Path != "" {
		span.SetName(c.Method() + " " + route.Path)
	}
	status := requestStatus(c, err)
	span.SetAttributes(semconv.HTTPResponseStatusCode(status))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	} else if status >= 500 {
		span.SetStatus(codes.Error, "HTTP "+strconv.Itoa(status))
	}
	propagator.Inject(ctx, fiberCarrier{c: c})
	return err
}
