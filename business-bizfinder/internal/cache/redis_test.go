package cache

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/redis/go-redis/v9"
)

func TestNewClientEmptyURL(t *testing.T) {
	logs := captureLogs(t)
	setRedisURL(t, "")

	client, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client != nil {
		t.Fatal("empty REDIS_URL returned a client")
	}
	if !strings.Contains(logs.String(), `msg="redis cache disabled"`) {
		t.Fatalf("log = %q, want redis cache disabled", logs.String())
	}
}

func TestNewClientWhitespaceURL(t *testing.T) {
	logs := captureLogs(t)
	setRedisURL(t, "   ")

	client, err := NewClient()
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client != nil {
		t.Fatal("whitespace REDIS_URL returned a client")
	}
	if !strings.Contains(logs.String(), `msg="redis cache disabled"`) {
		t.Fatalf("log = %q, want redis cache disabled", logs.String())
	}
}

func TestNewClientInvalidURLDoesNotLeakSecret(t *testing.T) {
	const secret = "super-secret"
	logs := captureLogs(t)
	setRedisURL(t, "redis://:"+secret+"@192.0.2.1:6379/nope")

	client, err := NewClient()
	if client != nil {
		t.Fatal("invalid REDIS_URL returned a client")
	}
	if err == nil {
		t.Fatal("invalid REDIS_URL returned a nil error")
	}
	if err.Error() != errInvalidURL.Error() {
		t.Fatalf("error = %v, want %v", err, errInvalidURL)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(logs.String(), secret) {
		t.Fatalf("URL leaked in error %q or log %q", err, logs.String())
	}
	if strings.Contains(logs.String(), "redis cache enabled") {
		t.Fatalf("invalid URL logged cache enabled: %s", logs.String())
	}
}

func TestNewClientClosedAddrSkipsPing(t *testing.T) {
	const secret = "super-secret"
	logs := captureLogs(t)
	// 192.0.2.1 is documentation range. A startup Ping would wait on the dial timeout.
	setRedisURL(t, "redis://:"+secret+"@192.0.2.1:6379/0")

	start := time.Now()
	client, err := NewClient()
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("NewClient: %v", err)
	}
	if client == nil {
		t.Fatal("non-empty REDIS_URL returned a nil client")
	}
	t.Cleanup(func() { _ = client.Close() })
	if elapsed > 100*time.Millisecond {
		t.Fatalf("NewClient took %s; startup must not dial or Ping", elapsed)
	}

	opt := client.client.Options()
	if !opt.ContextTimeoutEnabled {
		t.Fatal("ContextTimeoutEnabled is false")
	}
	if opt.DialTimeout != commandTimeout || opt.ReadTimeout != commandTimeout || opt.WriteTimeout != commandTimeout {
		t.Fatalf("timeouts = dial %s read %s write %s, want %s", opt.DialTimeout, opt.ReadTimeout, opt.WriteTimeout, commandTimeout)
	}
	// MaxRetries -1 disables retries. go-redis normalizes that to 0.
	if opt.MaxRetries != 0 {
		t.Fatalf("MaxRetries = %d, want 0 (set from -1)", opt.MaxRetries)
	}
	if opt.PoolSize != 10 {
		t.Fatalf("PoolSize = %d, want 10", opt.PoolSize)
	}
	if opt.MinIdleConns != 0 {
		t.Fatalf("MinIdleConns = %d, want 0", opt.MinIdleConns)
	}
	if opt.Addr != "192.0.2.1:6379" {
		t.Fatalf("Addr = %s, want 192.0.2.1:6379", opt.Addr)
	}
	text := logs.String()
	if !strings.Contains(text, `msg="redis cache enabled"`) {
		t.Fatalf("log = %q, want redis cache enabled", text)
	}
	if strings.Contains(text, secret) || strings.Contains(text, "192.0.2.1") || strings.Contains(text, "redis://") {
		t.Fatalf("log contains the URL: %s", text)
	}
}

func TestCommandContextDoesNotCancelParent(t *testing.T) {
	parent, stop := context.WithCancel(context.Background())
	defer stop()

	child, cancel := commandContext(parent)
	deadline, ok := child.Deadline()
	if !ok {
		t.Fatal("command context has no deadline")
	}
	remaining := time.Until(deadline)
	if remaining < 150*time.Millisecond || remaining > 250*time.Millisecond {
		t.Fatalf("command timeout = %s, want about 200ms", remaining)
	}

	cancel()
	if parent.Err() != nil {
		t.Fatal("canceling the command context canceled the parent")
	}
	if child.Err() == nil {
		t.Fatal("command context still active after cancel")
	}
}

func TestRedisNilIsMiss(t *testing.T) {
	if !isMiss(redis.Nil) {
		t.Fatal("redis.Nil is an error, want a miss")
	}
	if isMiss(errInvalidURL) {
		t.Fatal("invalid URL is a miss")
	}
	if isMiss(nil) {
		t.Fatal("nil error is a miss")
	}
}

func setRedisURL(t *testing.T, value string) {
	t.Helper()
	prev := common.GetEnv("REDIS_URL")
	common.SetEnv("REDIS_URL", value)
	t.Cleanup(func() { common.SetEnv("REDIS_URL", prev) })
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })
	return &buf
}
