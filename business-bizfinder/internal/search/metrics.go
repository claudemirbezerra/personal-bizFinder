package search

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

const (
	// BackendElasticsearch is the Prometheus label when the index answered.
	BackendElasticsearch = "elasticsearch"
	// BackendCatalog is the Prometheus label when the catalog list answered.
	BackendCatalog = "catalog"
)

// searchRequests counts answered searches. It is registered on the default
// Prometheus registry that GET /metrics already exposes.
var searchRequests = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Name: "business_search_requests_total",
		Help: "Business search responses served by the Elasticsearch index or the catalog fallback.",
	},
	[]string{"backend"},
)

// RecordBackend increments business_search_requests_total for backend
// (elasticsearch or catalog). Failed searches are not counted.
func RecordBackend(backend string) {
	searchRequests.WithLabelValues(backend).Inc()
}
