package search

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/domain"
)

const (
	defaultExportPageSize = 100
	reindexHTTPTimeout    = 30 * time.Second
	indexTemplateName     = "businesses"
)

// CatalogSource pages every catalog row that belongs in the search index.
type CatalogSource interface {
	ExportBusinesses(ctx context.Context, page, size int) ([]domain.BusinessCatalogRow, error)
}

type reindexConfig struct {
	pageSize    int
	afterDelete func(context.Context) error
}

// Option adjusts a rebuild. The command uses none of them.
type Option func(*reindexConfig)

// WithPageSize sets how many catalog rows are read and bulk-indexed at once.
func WithPageSize(n int) Option {
	return func(cfg *reindexConfig) {
		if n > 0 {
			cfg.pageSize = n
		}
	}
}

// WithAfterDelete runs after the index is deleted and before it is created.
// Search uses the catalog while the index is missing.
func WithAfterDelete(fn func(context.Context) error) Option {
	return func(cfg *reindexConfig) {
		cfg.afterDelete = fn
	}
}

// Reindex deletes the businesses index, recreates it from the versioned
// template, and bulk-loads every catalog row with _id equal to the business id.
// It returns the number of documents written.
func Reindex(ctx context.Context, source CatalogSource, opts ...Option) (int, error) {
	if source == nil {
		return 0, fmt.Errorf("reindex: catalog source is nil")
	}
	cfg := reindexConfig{pageSize: defaultExportPageSize}
	for _, opt := range opts {
		opt(&cfg)
	}

	client, err := NewClient()
	if err != nil {
		return 0, fmt.Errorf("reindex: %w", err)
	}
	if client == nil {
		return 0, fmt.Errorf("reindex: ELASTICSEARCH_URL is empty")
	}

	if err := client.deleteIndex(ctx); err != nil {
		return 0, err
	}
	if cfg.afterDelete != nil {
		if err := cfg.afterDelete(ctx); err != nil {
			return 0, err
		}
	}
	template, err := os.ReadFile(indexTemplatePath())
	if err != nil {
		return 0, fmt.Errorf("reindex: read index template: %w", err)
	}
	if err := client.putIndexTemplate(ctx, template); err != nil {
		return 0, err
	}
	if err := client.createIndex(ctx); err != nil {
		return 0, err
	}

	written := 0
	for page := 1; ; page++ {
		rows, err := source.ExportBusinesses(ctx, page, cfg.pageSize)
		if err != nil {
			return written, err
		}
		if len(rows) == 0 {
			return written, nil
		}
		if err := client.bulkIndex(ctx, rows); err != nil {
			return written, err
		}
		written += len(rows)
		if len(rows) < cfg.pageSize {
			return written, nil
		}
	}
}

func indexTemplatePath() string {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return filepath.Join("infra", "elasticsearch", "businesses-index-template.json")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..", "infra", "elasticsearch", "businesses-index-template.json")
}

func (c *Client) deleteIndex(ctx context.Context) error {
	status, body, err := c.admin(ctx, http.MethodDelete, c.baseURL+"/"+c.index, nil)
	if err != nil {
		return fmt.Errorf("reindex: delete index: %w", err)
	}
	if status == http.StatusNotFound {
		return nil
	}
	if status >= 300 {
		return fmt.Errorf("reindex: delete index: %s: %s", http.StatusText(status), bytes.TrimSpace(body))
	}
	return nil
}

func (c *Client) putIndexTemplate(ctx context.Context, template []byte) error {
	status, body, err := c.admin(ctx, http.MethodPut, c.baseURL+"/_index_template/"+indexTemplateName, template)
	if err != nil {
		return fmt.Errorf("reindex: put index template: %w", err)
	}
	if status >= 300 {
		return fmt.Errorf("reindex: put index template: %s: %s", http.StatusText(status), bytes.TrimSpace(body))
	}
	return nil
}

func (c *Client) createIndex(ctx context.Context) error {
	status, body, err := c.admin(ctx, http.MethodPut, c.baseURL+"/"+c.index, nil)
	if err != nil {
		return fmt.Errorf("reindex: create index: %w", err)
	}
	if status >= 300 {
		return fmt.Errorf("reindex: create index: %s: %s", http.StatusText(status), bytes.TrimSpace(body))
	}
	return nil
}

func (c *Client) bulkIndex(ctx context.Context, rows []domain.BusinessCatalogRow) error {
	payload, err := bulkBody(rows)
	if err != nil {
		return err
	}
	status, body, err := c.admin(ctx, http.MethodPost, c.baseURL+"/"+c.index+"/_bulk?refresh=true", payload)
	if err != nil {
		return fmt.Errorf("reindex: bulk index: %w", err)
	}
	if status >= 300 {
		return fmt.Errorf("reindex: bulk index: %s: %s", http.StatusText(status), bytes.TrimSpace(body))
	}
	var parsed struct {
		Errors bool `json:"errors"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("reindex: bulk index: decode response: %w", err)
	}
	if parsed.Errors {
		return fmt.Errorf("reindex: bulk index: item errors: %s", bytes.TrimSpace(body))
	}
	return nil
}

func bulkBody(rows []domain.BusinessCatalogRow) ([]byte, error) {
	var buf bytes.Buffer
	for _, row := range rows {
		id, err := strconv.ParseInt(row.ID, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("reindex: business id %q: %w", row.ID, err)
		}
		meta, err := json.Marshal(map[string]any{
			"index": map[string]string{"_id": row.ID},
		})
		if err != nil {
			return nil, err
		}
		doc, err := json.Marshal(indexDocument{
			ID:           id,
			Name:         row.Name,
			Description:  row.Description,
			Category:     row.Category,
			City:         row.City,
			State:        row.State,
			Country:      row.Country,
			Lat:          row.Lat,
			Lng:          row.Lng,
			AvgRating:    row.AvgRating,
			ReviewCount:  row.ReviewCount,
			RankingScore: row.RankingScore,
			CreatedAt:    row.CreatedAt.UTC().Format(time.RFC3339),
			UpdatedAt:    row.UpdatedAt.UTC().Format(time.RFC3339),
		})
		if err != nil {
			return nil, err
		}
		buf.Write(meta)
		buf.WriteByte('\n')
		buf.Write(doc)
		buf.WriteByte('\n')
	}
	return buf.Bytes(), nil
}

type indexDocument struct {
	ID           int64    `json:"id"`
	Name         string   `json:"name"`
	Description  string   `json:"description"`
	Category     string   `json:"category"`
	City         string   `json:"city"`
	State        string   `json:"state"`
	Country      string   `json:"country"`
	Lat          *float64 `json:"lat,omitempty"`
	Lng          *float64 `json:"lng,omitempty"`
	AvgRating    float64  `json:"avg_rating"`
	ReviewCount  int      `json:"review_count"`
	RankingScore float64  `json:"ranking_score"`
	CreatedAt    string   `json:"created_at"`
	UpdatedAt    string   `json:"updated_at"`
}

func (c *Client) admin(ctx context.Context, method, url string, body []byte) (int, []byte, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, reader)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		if method == http.MethodPost && bytes.Contains([]byte(url), []byte("/_bulk")) {
			req.Header.Set("Content-Type", "application/x-ndjson")
		} else {
			req.Header.Set("Content-Type", "application/json")
		}
	}
	httpClient := &http.Client{Timeout: reindexHTTPTimeout}
	res, err := httpClient.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, payload, nil
}
