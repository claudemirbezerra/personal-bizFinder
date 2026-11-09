package search

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/elastic/go-elasticsearch/v8"
)

const (
	defaultIndex          = "businesses"
	requestTimeout        = 2 * time.Second
	envElasticsearchURL   = "ELASTICSEARCH_URL"
	envElasticsearchIndex = "ELASTICSEARCH_INDEX"
)

// Client wraps the official Elasticsearch client for the businesses index.
// A nil *Client means search is disabled (empty ELASTICSEARCH_URL).
type Client struct {
	es    *elasticsearch.Client
	index string
}

// NewClient builds an Elasticsearch client from ELASTICSEARCH_URL and
// ELASTICSEARCH_INDEX. An empty URL returns (nil, nil) so callers stay on the
// catalog path. Request timeout is 2 seconds; timeout is treated as failure.
func NewClient() (*Client, error) {
	url := strings.TrimSpace(common.GetEnv(envElasticsearchURL))
	if url == "" {
		return nil, nil
	}

	index := strings.TrimSpace(common.GetEnv(envElasticsearchIndex))
	if index == "" {
		index = defaultIndex
	}

	es, err := elasticsearch.NewClient(elasticsearch.Config{
		Addresses:    []string{url},
		DisableRetry: true,
		Transport: &timeoutRoundTripper{
			timeout: requestTimeout,
			base:    http.DefaultTransport,
		},
	})
	if err != nil {
		return nil, err
	}

	return &Client{es: es, index: index}, nil
}

// Index returns the configured index name (default businesses).
func (c *Client) Index() string {
	if c == nil {
		return defaultIndex
	}
	return c.index
}

// timeoutRoundTripper applies a per-request deadline so ES calls fail within
// the search timeout budget instead of hanging on a slow or missing cluster.
type timeoutRoundTripper struct {
	timeout time.Duration
	base    http.RoundTripper
}

func (t *timeoutRoundTripper) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	ctx, cancel := context.WithTimeout(req.Context(), t.timeout)
	resp, err := base.RoundTrip(req.WithContext(ctx))
	if err != nil {
		cancel()
		return nil, err
	}
	resp.Body = &cancelOnClose{ReadCloser: resp.Body, cancel: cancel}
	return resp, nil
}

type cancelOnClose struct {
	io.ReadCloser
	cancel context.CancelFunc
}

func (c *cancelOnClose) Close() error {
	err := c.ReadCloser.Close()
	c.cancel()
	return err
}
