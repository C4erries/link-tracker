package scrappermetrics

import "github.com/prometheus/client_golang/prometheus"

var durationBuckets = []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000}

type Metrics struct {
	LinksOnTrack      *prometheus.GaugeVec
	RequestDurationMs *prometheus.HistogramVec
	APIRequests       *prometheus.CounterVec
}

func New(reg *prometheus.Registry) *Metrics {
	m := &Metrics{
		LinksOnTrack: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Name: "links_on_track_total",
			Help: "Number of links in the database placed under monitoring.",
		}, []string{"tracked_source"}),

		RequestDurationMs: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "request_duration_ms_total",
			Help:    "Duration of one operation in milliseconds.",
			Buckets: durationBuckets,
		}, []string{"scope", "scope_type"}),

		APIRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "api_requests_total",
			Help: "Total number of API requests received by the scrapper service.",
		}, []string{"source"}),
	}

	reg.MustRegister(m.LinksOnTrack, m.RequestDurationMs, m.APIRequests)

	return m
}
