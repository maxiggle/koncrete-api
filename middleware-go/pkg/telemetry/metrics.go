package telemetry

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

type Metrics struct {
	RequestsTotal           *prometheus.CounterVec
	TokensConsumedTotal     *prometheus.CounterVec
	RequestDurationSeconds  *prometheus.HistogramVec
	PIIDetectedTotal        *prometheus.CounterVec
	RateLimitExceededTotal  *prometheus.CounterVec
	CostEstimatedDollars    *prometheus.CounterVec
}

var globalMetrics *Metrics

func InitMetrics(reg prometheus.Registerer) *Metrics {
	factory := promauto.With(reg)

	m := &Metrics{
		RequestsTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Name: "llm_requests_total",
				Help: "Total number of LLM completion requests processed by the gateway",
			},
			[]string{"model", "status_code", "tier"},
		),
		TokensConsumedTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Name: "llm_tokens_consumed_total",
				Help: "Total tokens consumed across prompts and completions",
			},
			[]string{"token_type", "model", "api_key_id"},
		),
		RequestDurationSeconds: factory.NewHistogramVec(
			prometheus.HistogramOpts{
				Name:    "llm_request_duration_seconds",
				Help:    "Latency of LLM requests in seconds",
				Buckets: []float64{0.1, 0.25, 0.5, 1.0, 2.0, 5.0, 10.0, 30.0, 60.0},
			},
			[]string{"model", "status_code"},
		),
		PIIDetectedTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Name: "llm_pii_detected_total",
				Help: "Total count of detected PII entities in incoming prompts",
			},
			[]string{"pii_type", "action"},
		),
		RateLimitExceededTotal: factory.NewCounterVec(
			prometheus.CounterOpts{
				Name: "llm_token_rate_limit_exceeded_total",
				Help: "Total number of requests blocked due to token quota or TPM exhaustion",
			},
			[]string{"api_key_id", "reason"},
		),
		CostEstimatedDollars: factory.NewCounterVec(
			prometheus.CounterOpts{
				Name: "llm_cost_estimated_dollars_total",
				Help: "Estimated cost in USD for LLM usage",
			},
			[]string{"model", "api_key_id"},
		),
	}

	globalMetrics = m
	return m
}

func GetMetrics() *Metrics {
	if globalMetrics == nil {
		globalMetrics = InitMetrics(prometheus.DefaultRegisterer)
	}
	return globalMetrics
}
