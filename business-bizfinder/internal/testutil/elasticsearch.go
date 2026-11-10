//go:build integration || e2e

package testutil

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
	"strings"
	"time"

	"github.com/claudemirbezera/business-bizfinder/internal/common"
	"github.com/testcontainers/testcontainers-go"
	esmodule "github.com/testcontainers/testcontainers-go/modules/elasticsearch"
)

const (
	elasticsearchImage = "docker.elastic.co/elasticsearch/elasticsearch:8.19.0"
	businessesIndex    = "businesses"
)

// Elasticsearch is a disposable 8.19.0 node with the businesses index ready.
type Elasticsearch struct {
	container *esmodule.ElasticsearchContainer
	URL       string
	client    *http.Client
}

// StartElasticsearch boots Elasticsearch with security disabled, applies the
// versioned businesses template, creates the index, and points process config
// at the container URL.
func StartElasticsearch(ctx context.Context) (*Elasticsearch, error) {
	container, err := esmodule.Run(ctx, elasticsearchImage,
		testcontainers.WithEnv(map[string]string{
			"xpack.security.enabled": "false",
			"ES_JAVA_OPTS":           "-Xms512m -Xmx512m",
		}),
	)
	es := &Elasticsearch{
		container: container,
		client:    &http.Client{Timeout: 10 * time.Second},
	}
	if err != nil {
		return es, fmt.Errorf("start elasticsearch: %w", err)
	}

	es.URL = strings.TrimRight(container.Settings.Address, "/")
	common.SetEnv("ELASTICSEARCH_URL", es.URL)
	common.SetEnv("ELASTICSEARCH_INDEX", businessesIndex)

	if err := es.applyTemplate(ctx); err != nil {
		return es, err
	}
	if err := es.createIndex(ctx); err != nil {
		return es, err
	}
	return es, nil
}

// Terminate stops the container.
func (e *Elasticsearch) Terminate(ctx context.Context) error {
	if e == nil || e.container == nil {
		return nil
	}
	return e.container.Terminate(ctx)
}

// ResetIndex deletes and recreates the businesses index from the template.
func (e *Elasticsearch) ResetIndex(ctx context.Context) error {
	if err := e.deleteIndex(ctx); err != nil {
		return err
	}
	return e.createIndex(ctx)
}

// IndexDocument upserts one business document and refreshes so it is searchable.
func (e *Elasticsearch) IndexDocument(ctx context.Context, id string, doc map[string]any) error {
	body, err := json.Marshal(doc)
	if err != nil {
		return err
	}
	url := fmt.Sprintf("%s/%s/_doc/%s?refresh=true", e.URL, businessesIndex, id)
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := e.client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		payload, _ := io.ReadAll(res.Body)
		return fmt.Errorf("index document %s: %s: %s", id, res.Status, payload)
	}
	return nil
}

func (e *Elasticsearch) applyTemplate(ctx context.Context) error {
	body, err := indexTemplateJSON()
	if err != nil {
		return err
	}
	url := e.URL + "/_index_template/businesses"
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := e.client.Do(req)
	if err != nil {
		return fmt.Errorf("put index template: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		payload, _ := io.ReadAll(res.Body)
		return fmt.Errorf("put index template: %s: %s", res.Status, payload)
	}
	return nil
}

func (e *Elasticsearch) createIndex(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPut, e.URL+"/"+businessesIndex, nil)
	if err != nil {
		return err
	}
	res, err := e.client.Do(req)
	if err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		payload, _ := io.ReadAll(res.Body)
		return fmt.Errorf("create index: %s: %s", res.Status, payload)
	}
	return nil
}

func (e *Elasticsearch) deleteIndex(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodDelete, e.URL+"/"+businessesIndex, nil)
	if err != nil {
		return err
	}
	res, err := e.client.Do(req)
	if err != nil {
		return fmt.Errorf("delete index: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return nil
	}
	if res.StatusCode >= 300 {
		payload, _ := io.ReadAll(res.Body)
		return fmt.Errorf("delete index: %s: %s", res.Status, payload)
	}
	return nil
}

func indexTemplateJSON() ([]byte, error) {
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		return nil, fmt.Errorf("locate index template")
	}
	path := filepath.Join(filepath.Dir(file), "..", "..", "..", "infra", "elasticsearch", "businesses-index-template.json")
	return os.ReadFile(path)
}
