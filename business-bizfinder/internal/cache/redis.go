package cache

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/redis/go-redis/v9"
)

const (
	envRedisURL     = "REDIS_URL"
	commandTimeout  = 200 * time.Millisecond
	searchTTL       = 120 * time.Second
	detailTTL       = 5 * time.Minute
	searchKeyPrefix = "search:v1:"
)

// searchIdentity is the canonical JSON hashed into a search key.
// Field order is the hash input. q is already lowercased.
type searchIdentity struct {
	Q        string `json:"q"`
	Category string `json:"category"`
	Location string `json:"location"`
	Page     int    `json:"page"`
	Size     int    `json:"size"`
}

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

func searchKey(req domain.SearchBusinessesRequest) (string, error) {
	body, err := json.Marshal(searchIdentity{
		Q:        strings.ToLower(req.Term),
		Category: req.Category,
		Location: req.Location,
		Page:     req.Page,
		Size:     req.Size,
	})
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(body)
	return searchKeyPrefix + hex.EncodeToString(sum[:]), nil
}

// GetSearch returns a stored search page. hit is false for a missing key and
// for a value that is not a JSON array. redis.Nil is not an error. A command
// failure is returned so the caller can keep the search path.
func (c *Client) GetSearch(ctx context.Context, req domain.SearchBusinessesRequest) ([]domain.BusinessResponse, bool, error) {
	if c == nil || c.client == nil {
		return nil, false, nil
	}
	key, err := searchKey(req)
	if err != nil {
		return nil, false, err
	}
	cmdCtx, cancel := commandContext(ctx)
	defer cancel()
	raw, err := c.client.Get(cmdCtx, key).Bytes()
	if isMiss(err) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	var rows []domain.BusinessResponse
	if err := json.Unmarshal(raw, &rows); err != nil {
		return nil, false, nil
	}
	if rows == nil {
		rows = []domain.BusinessResponse{}
	}
	return rows, true, nil
}

// SetSearch stores a successful index page for 120 seconds from this SET.
// A nil slice is stored as an empty JSON array. The caller passes page and
// size after the search defaults. Catalog writes do not delete search:v1:* keys.
func (c *Client) SetSearch(ctx context.Context, req domain.SearchBusinessesRequest, rows []domain.BusinessResponse) error {
	if c == nil || c.client == nil {
		return nil
	}
	if rows == nil {
		rows = []domain.BusinessResponse{}
	}
	key, err := searchKey(req)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	cmdCtx, cancel := commandContext(ctx)
	defer cancel()
	return c.client.Set(cmdCtx, key, payload, searchTTL).Err()
}

func detailKey(id string) string {
	return "business:" + strings.TrimSpace(id)
}

// GetDetail returns one stored business. hit is false when the key is missing
// or the value is not a JSON object. redis.Nil is not an error.
func (c *Client) GetDetail(ctx context.Context, id string) (domain.BusinessResponse, bool, error) {
	if c == nil || c.client == nil {
		return domain.BusinessResponse{}, false, nil
	}
	cmdCtx, cancel := commandContext(ctx)
	defer cancel()
	raw, err := c.client.Get(cmdCtx, detailKey(id)).Bytes()
	if isMiss(err) {
		return domain.BusinessResponse{}, false, nil
	}
	if err != nil {
		return domain.BusinessResponse{}, false, err
	}
	var row domain.BusinessResponse
	if err := json.Unmarshal(raw, &row); err != nil {
		return domain.BusinessResponse{}, false, nil
	}
	return row, true, nil
}

// SetDetail stores one public business detail for 5 minutes from this SET.
func (c *Client) SetDetail(ctx context.Context, id string, row domain.BusinessResponse) error {
	if c == nil || c.client == nil {
		return nil
	}
	payload, err := json.Marshal(row)
	if err != nil {
		return err
	}
	cmdCtx, cancel := commandContext(ctx)
	defer cancel()
	return c.client.Set(cmdCtx, detailKey(id), payload, detailTTL).Err()
}

// ForgetDetail deletes business:{id}. A missing key is not an error.
func (c *Client) ForgetDetail(ctx context.Context, id string) error {
	if c == nil || c.client == nil {
		return nil
	}
	cmdCtx, cancel := commandContext(ctx)
	defer cancel()
	return c.client.Del(cmdCtx, detailKey(id)).Err()
}
