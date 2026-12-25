package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	HTTPRequestsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "http_requests_total",
			Help: "Total number of HTTP requests handled by the API.",
		},
		[]string{"method", "route", "status"},
	)

	HTTPRequestDuration = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "http_request_duration_seconds",
			Help:    "HTTP request latency in seconds.",
			Buckets: prometheus.DefBuckets,
		},
		[]string{"method", "route", "status"},
	)

	CircuitBreakerState = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "circuit_breaker_state",
			Help: "Current state of circuit breaker (0=closed, 1=half-open, 2=open).",
		},
		[]string{"name"},
	)

	CircuitBreakerStateChangesTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "circuit_breaker_state_changes_total",
			Help: "Total number of circuit breaker state transitions.",
		},
		[]string{"name", "from", "to"},
	)

	CheatQueueLength = promauto.NewGauge(
		prometheus.GaugeOpts{
			Name: "anti_cheat_queue_length",
			Help: "Current number of pending anti-cheat events in the Redis queue.",
		},
	)

	CronJobRunsTotal = promauto.NewCounterVec(
		prometheus.CounterOpts{
			Name: "cronjob_runs_total",
			Help: "Total number of cronjob executions by job name and status.",
		},
		[]string{"job", "status"},
	)

	CronJobLastSuccessTimestamp = promauto.NewGaugeVec(
		prometheus.GaugeOpts{
			Name: "cronjob_last_success_timestamp_seconds",
			Help: "Unix timestamp of the last successful cronjob execution.",
		},
		[]string{"job"},
	)

	CronJobDurationSeconds = promauto.NewHistogramVec(
		prometheus.HistogramOpts{
			Name:    "cronjob_duration_seconds",
			Help:    "Duration of cronjob executions in seconds.",
			Buckets: []float64{0.1, 0.5, 1, 5, 10, 30, 60, 300},
		},
		[]string{"job"},
	)
)

// RecordCronJob records execution status and duration for a cronjob.
func RecordCronJob(job string, start time.Time, err error) {
	CronJobDurationSeconds.WithLabelValues(job).Observe(time.Since(start).Seconds())
	if err != nil {
		CronJobRunsTotal.WithLabelValues(job, "error").Inc()
		return
	}
	CronJobRunsTotal.WithLabelValues(job, "success").Inc()
	CronJobLastSuccessTimestamp.WithLabelValues(job).SetToCurrentTime()
}
