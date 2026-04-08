package service

import (
	"context"
	"time"

	"github.com/prometheus/client_golang/prometheus"
)

// Metrics holds Prometheus metrics used by the service.
type Metrics struct {
	Registry           *prometheus.Registry
	EventsAccepted     prometheus.Counter
	EventsDeduplicated prometheus.Counter
	DeliveriesClaimed  prometheus.Counter
	DeliveryAttempts   *prometheus.CounterVec
	DeliveryDuration   prometheus.Histogram
	RetryDelay         prometheus.Histogram
	LeaseRecovered     prometheus.Counter
}

// NewMetrics builds a dedicated Prometheus registry for the service.
func NewMetrics(readyFn func() float64, inflightFn func() float64) *Metrics {
	registry := prometheus.NewRegistry()

	metrics := &Metrics{
		Registry: registry,
		EventsAccepted: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "events_accepted_total",
			Help: "Total number of newly accepted events.",
		}),
		EventsDeduplicated: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "events_deduplicated_total",
			Help: "Total number of idempotent event ingest duplicates.",
		}),
		DeliveriesClaimed: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "deliveries_claimed_total",
			Help: "Total number of deliveries claimed by workers.",
		}),
		DeliveryAttempts: prometheus.NewCounterVec(prometheus.CounterOpts{
			Name: "delivery_attempts_total",
			Help: "Total number of delivery attempts partitioned by outcome.",
		}, []string{"outcome"}),
		DeliveryDuration: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "delivery_duration_seconds",
			Help:    "HTTP delivery attempt duration in seconds.",
			Buckets: prometheus.DefBuckets,
		}),
		RetryDelay: prometheus.NewHistogram(prometheus.HistogramOpts{
			Name:    "retry_delay_seconds",
			Help:    "Scheduled retry delay in seconds.",
			Buckets: prometheus.DefBuckets,
		}),
		LeaseRecovered: prometheus.NewCounter(prometheus.CounterOpts{
			Name: "lease_recovered_total",
			Help: "Total number of expired delivery leases recovered back into the queue.",
		}),
	}

	registry.MustRegister(
		metrics.EventsAccepted,
		metrics.EventsDeduplicated,
		metrics.DeliveriesClaimed,
		metrics.DeliveryAttempts,
		metrics.DeliveryDuration,
		metrics.RetryDelay,
		metrics.LeaseRecovered,
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "deliveries_ready",
			Help: "Number of deliveries that are ready to be claimed now.",
		}, readyFn),
		prometheus.NewGaugeFunc(prometheus.GaugeOpts{
			Name: "deliveries_inflight",
			Help: "Number of deliveries currently leased by workers.",
		}, inflightFn),
	)

	return metrics
}

// MetricCountWithTimeout wraps a DB-backed metric callback with a short timeout.
func MetricCountWithTimeout(fn func(context.Context) (int64, error)) func() float64 {
	return func() float64 {
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()

		value, err := fn(ctx)
		if err != nil {
			return 0
		}
		return float64(value)
	}
}
