package cache

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

// Cache hit/miss series for search and detail paths (FR-007). Registered on the
// default Prometheus registry that GET /metrics already exposes.
var (
	cacheHits = promauto.NewCounter(prometheus.CounterOpts{
		Name: "business_cache_hit_total",
		Help: "Business search/detail responses served from Redis cache.",
	})
	cacheMisses = promauto.NewCounter(prometheus.CounterOpts{
		Name: "business_cache_miss_total",
		Help: "Business search/detail cache misses that proceeded to index or catalog.",
	})
)

// RecordHit increments business_cache_hit_total when Redis served the response.
func RecordHit() {
	cacheHits.Inc()
}

// RecordMiss increments business_cache_miss_total when Redis missed and the
// handler continued to the index/catalog path. Bypass (disabled/error) does not count.
func RecordMiss() {
	cacheMisses.Inc()
}
