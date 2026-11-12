package cache

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/redis/go-redis/v9"
)

const (
	envRedisURL    = "REDIS_URL"
	commandTimeout = 200 * time.Millisecond
)

// errInvalidURL is returned when REDIS_URL is set but cannot be parsed.
// The URL itself is omitted because it may contain a password.
var errInvalidURL = errors.New("invalid REDIS_URL")

// Client is the Redis cache-aside client. A nil *Client means the cache is
// disabled (empty REDIS_URL) and callers keep the existing search or detail path.
type Client struct {
	client *redis.Client
}

// NewClient builds a client from REDIS_URL. An empty URL returns (nil, nil)
// and does not dial. A URL that parses returns a client even when dial or Ping
// would fail; startup does not Ping, so a later recovery does not need a
// process restart. The URL is never logged.
func NewClient() (*Client, error) {
	raw := strings.TrimSpace(common.GetEnv(envRedisURL))
	if raw == "" {
		slog.Info("redis cache disabled")
		return nil, nil
	}

	opt, err := redis.ParseURL(raw)
	if err != nil {
		return nil, errInvalidURL
	}
	opt.ContextTimeoutEnabled = true
	opt.DialTimeout = commandTimeout
	opt.ReadTimeout = commandTimeout
	opt.WriteTimeout = commandTimeout
	opt.MaxRetries = -1
	opt.PoolSize = 10

	slog.Info("redis cache enabled")
	return &Client{client: redis.NewClient(opt)}, nil
}

// Close releases the connection pool. A nil client is a no-op.
func (c *Client) Close() error {
	if c == nil || c.client == nil {
		return nil
	}
	return c.client.Close()
}

// commandContext is the deadline for one Redis command. Canceling the child
// does not cancel parent, so a cache timeout cannot abort Elasticsearch or Postgres.
func commandContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return context.WithTimeout(parent, commandTimeout)
}

// isMiss reports a key that is not stored. redis.Nil is not a command failure.
func isMiss(err error) bool {
	return errors.Is(err, redis.Nil)
}
