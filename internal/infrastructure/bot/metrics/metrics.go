package botmetrics

import "github.com/prometheus/client_golang/prometheus"

var durationBuckets = []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500}

type Metrics struct {
	CommandRequests   *prometheus.CounterVec
	CommandDurationMs *prometheus.HistogramVec
	SentNotifications prometheus.Counter
}

func New(reg *prometheus.Registry) *Metrics {
	m := &Metrics{
		CommandRequests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "command_requests_total",
			Help: "Total number of bot commands processed.",
		}, []string{"command"}),

		CommandDurationMs: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Name:    "command_duration_ms_total",
			Help:    "Duration of one operation in milliseconds.",
			Buckets: durationBuckets,
		}, []string{"scope", "scope_type"}),

		SentNotifications: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "sent_notification_total",
			Help: "Total number of notifications sent to Telegram users.",
		}),
	}

	reg.MustRegister(m.CommandRequests, m.CommandDurationMs, m.SentNotifications)

	return m
}
