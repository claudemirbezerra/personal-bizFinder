package search

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/claudemirbezera/business-bizfinder/internal/domain"
	"github.com/elastic/go-elasticsearch/v8"
)

const (
	defaultIndex          = "businesses"
	requestTimeout        = 2 * time.Second
	envElasticsearchURL   = "ELASTICSEARCH_URL"
	envElasticsearchIndex = "ELASTICSEARCH_INDEX"
)

// ErrUnavailable is returned when the index times out, the transport fails, or
// the index is missing. Callers may fall back to the catalog.
var ErrUnavailable = errors.New("search index unavailable")

// Client wraps the official Elasticsearch client for the businesses index.
// A nil *Client means search is disabled (empty ELASTICSEARCH_URL).
type Client struct {
	es      *elasticsearch.Client
	index   string
	baseURL string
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

	return &Client{es: es, index: index, baseURL: strings.TrimRight(url, "/")}, nil
}

// Index returns the configured index name (default businesses).
func (c *Client) Index() string {
	if c == nil {
		return defaultIndex
	}
	return c.index
}

// Search runs the businesses query and maps hits to BusinessResponse.
// Zero hits return an empty slice. Timeout, transport failure, and a missing
// index return ErrUnavailable.
func (c *Client) Search(ctx context.Context, req domain.SearchBusinessesRequest) ([]domain.BusinessResponse, error) {
	if c == nil || c.es == nil {
		return nil, ErrUnavailable
	}

	payload, err := json.Marshal(BuildSearchBody(req))
	if err != nil {
		return nil, fmt.Errorf("%w: marshal query: %v", ErrUnavailable, err)
	}

	res, err := c.es.Search(
		c.es.Search.WithContext(ctx),
		c.es.Search.WithIndex(c.index),
		c.es.Search.WithBody(bytes.NewReader(payload)),
	)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	defer res.Body.Close()

	if res.IsError() {
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode == http.StatusNotFound {
			return nil, fmt.Errorf("%w: index missing: %s", ErrUnavailable, strings.TrimSpace(string(body)))
		}
		return nil, fmt.Errorf("%w: elasticsearch %s: %s", ErrUnavailable, res.Status(), strings.TrimSpace(string(body)))
	}

	var parsed searchResponse
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("%w: decode response: %v", ErrUnavailable, err)
	}

	out := make([]domain.BusinessResponse, 0, len(parsed.Hits.Hits))
	for _, hit := range parsed.Hits.Hits {
		out = append(out, hit.toBusinessResponse())
	}
	return out, nil
}

type searchResponse struct {
	Hits struct {
		Hits []searchHit `json:"hits"`
	} `json:"hits"`
}

type searchHit struct {
	ID     string          `json:"_id"`
	Source json.RawMessage `json:"_source"`
}

type searchSource struct {
	ID           any     `json:"id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Category     string  `json:"category"`
	City         string  `json:"city"`
	State        string  `json:"state"`
	AvgRating    float64 `json:"avg_rating"`
	ReviewCount  int     `json:"review_count"`
	RankingScore float64 `json:"ranking_score"`
}

func (h searchHit) toBusinessResponse() domain.BusinessResponse {
	var src searchSource
	_ = json.Unmarshal(h.Source, &src)
	id := decimalID(src.ID)
	if id == "" {
		id = h.ID
	}
	return domain.BusinessResponse{
		ID:           id,
		Name:         src.Name,
		Description:  src.Description,
		Category:     src.Category,
		City:         src.City,
		State:        src.State,
		AvgRating:    src.AvgRating,
		ReviewCount:  src.ReviewCount,
		RankingScore: src.RankingScore,
	}
}

func decimalID(v any) string {
	switch id := v.(type) {
	case nil:
		return ""
	case string:
		return id
	case float64:
		return strconv.FormatInt(int64(id), 10)
	case json.Number:
		i, err := id.Int64()
		if err != nil {
			return id.String()
		}
		return strconv.FormatInt(i, 10)
	default:
		return fmt.Sprint(v)
	}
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
