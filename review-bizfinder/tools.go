//go:build tools

package tools

// Pins the review module dependencies until the service packages import them.
import (
	_ "github.com/Masterminds/squirrel"
	_ "github.com/go-ozzo/ozzo-validation/v4"
	_ "github.com/gofiber/adaptor/v2"
	_ "github.com/gofiber/fiber/v2"
	_ "github.com/gofiber/swagger"
	_ "github.com/google/go-cmp/cmp"
	_ "github.com/jackc/pgx/v5"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "github.com/prometheus/client_golang/prometheus"
	_ "github.com/spf13/cobra"
	_ "github.com/swaggo/swag"
	_ "github.com/testcontainers/testcontainers-go/modules/postgres"
	_ "golang.org/x/sync/errgroup"
	_ "gopkg.in/DataDog/dd-trace-go.v1/contrib/database/sql"
)
