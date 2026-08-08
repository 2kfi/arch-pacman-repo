package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	CacheHits = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pacman_cache_hits_total",
		Help: "Total number of package cache hits",
	})
	
	CacheMisses = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pacman_cache_misses_total",
		Help: "Total number of package cache misses",
	})

	BytesServedFromCache = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pacman_bytes_served_from_cache_total",
		Help: "Total bytes served directly from local cache (WAN bandwidth saved)",
	})

	BytesDownloadedUpstream = promauto.NewCounter(prometheus.CounterOpts{
		Name: "pacman_bytes_downloaded_upstream_total",
		Help: "Total bytes downloaded from upstream mirrors",
	})

	ActiveStreams = promauto.NewGauge(prometheus.GaugeOpts{
		Name: "pacman_active_streams",
		Help: "Current number of active upstream download streams",
	})
)
