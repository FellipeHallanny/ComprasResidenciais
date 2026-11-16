package observability

import (
	"context"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// --- Métricas de Transporte HTTP ---

// Dashboard: rate(compras_http_requests_total[5m])
// Dashboard: sum by (status) (rate(compras_http_requests_total[5m]))
// Dashboard: topk(5, sum by (path) (rate(compras_http_requests_total[5m])))
// SLI:       1 - (sum(rate(compras_http_requests_total{status=~"5.."}[5m])) / sum(rate(compras_http_requests_total[5m])))
// Alert:     sum(rate(compras_http_requests_total{status=~"5.."}[5m])) / sum(rate(compras_http_requests_total[5m])) > 0.01
var HTTPRequestsTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Namespace: "compras",
		Subsystem: "http",
		Name:      "requests_total",
		Help:      "Total de requisições HTTP processadas pela API.",
	},
	[]string{"method", "path", "status"},
)

// Dashboard: histogram_quantile(0.50, sum(rate(compras_http_request_duration_seconds_bucket[5m])) by (le))
// Dashboard: histogram_quantile(0.95, sum(rate(compras_http_request_duration_seconds_bucket[5m])) by (le))
// Dashboard: histogram_quantile(0.99, sum(rate(compras_http_request_duration_seconds_bucket[5m])) by (le))
// Dashboard: histogram_quantile(0.99, sum(rate(compras_http_request_duration_seconds_bucket[5m])) by (le, path))
// Alert:     histogram_quantile(0.99, sum(rate(compras_http_request_duration_seconds_bucket[5m])) by (le)) > 2
var HTTPRequestDuration = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Namespace: "compras",
		Subsystem: "http",
		Name:      "request_duration_seconds",
		Help:      "Histograma de latência das requisições HTTP em segundos.",
		Buckets:   []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10},
	},
	[]string{"method", "path", "status"},
)

// Dashboard: sum(rate(compras_http_response_size_bytes_sum[5m])) / sum(rate(compras_http_response_size_bytes_count[5m]))
var HTTPResponseSizeBytes = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Namespace: "compras",
		Subsystem: "http",
		Name:      "response_size_bytes",
		Help:      "Tamanho das respostas HTTP emitidas em bytes.",
		Buckets:   prometheus.ExponentialBuckets(100, 2, 10), // 100B até ~100KB
	},
	[]string{"method", "path"},
)

// Dashboard: compras_http_in_flight_requests
// Alert:     compras_http_in_flight_requests > 300
var HTTPInFlightRequests = promauto.NewGauge(
	prometheus.GaugeOpts{
		Namespace: "compras",
		Subsystem: "http",
		Name:      "in_flight_requests",
		Help:      "Número de requisições HTTP sendo executadas simultaneamente.",
	},
)

// --- Métricas do Banco de Dados PostgreSQL (pgxpool) ---

// Dashboard: compras_db_connections_active
// Dashboard: compras_db_connections_active / compras_db_connections_max
// Alert:     compras_db_connections_active / compras_db_connections_max > 0.90
var DBConnectionsActive = promauto.NewGauge(
	prometheus.GaugeOpts{
		Namespace: "compras",
		Subsystem: "db",
		Name:      "connections_active",
		Help:      "Número de conexões atualmente alocadas e em uso no pool.",
	},
)

// Dashboard: compras_db_connections_idle
var DBConnectionsIdle = promauto.NewGauge(
	prometheus.GaugeOpts{
		Namespace: "compras",
		Subsystem: "db",
		Name:      "connections_idle",
		Help:      "Número de conexões ociosas disponíveis no pool.",
	},
)

// Dashboard: compras_db_connections_max
var DBConnectionsMax = promauto.NewGauge(
	prometheus.GaugeOpts{
		Namespace: "compras",
		Subsystem: "db",
		Name:      "connections_max",
		Help:      "Capacidade máxima de conexões configurada no pool.",
	},
)

// Dashboard: rate(compras_db_acquire_count_total[5m])
var DBAcquireCountTotal = promauto.NewCounter(
	prometheus.CounterOpts{
		Namespace: "compras",
		Subsystem: "db",
		Name:      "acquire_count_total",
		Help:      "Total cumulativo de conexões requisitadas ao pool.",
	},
)

// Dashboard: rate(compras_db_empty_acquire_count_total[5m])
// Alert:     rate(compras_db_empty_acquire_count_total[5m]) > 1
var DBEmptyAcquireCountTotal = promauto.NewCounter(
	prometheus.CounterOpts{
		Namespace: "compras",
		Subsystem: "db",
		Name:      "empty_acquire_count_total",
		Help:      "Total de vezes que uma requisição de conexão teve que aguardar por esgotamento do pool.",
	},
)

// --- Métricas de Negócio & Domínio ---

// Dashboard: histogram_quantile(0.95, sum(rate(compras_receipt_processing_duration_seconds_bucket[5m])) by (le, parser))
// Alert:     histogram_quantile(0.99, sum(rate(compras_receipt_processing_duration_seconds_bucket[5m])) by (le, parser)) > 15
var ReceiptProcessingDuration = promauto.NewHistogramVec(
	prometheus.HistogramOpts{
		Namespace: "compras",
		Subsystem: "receipt",
		Name:      "processing_duration_seconds",
		Help:      "Tempo de processamento e extração do cupom fiscal (Gemini AI / SEFAZ / Manual).",
		Buckets:   []float64{.1, .5, 1, 2.5, 5, 10, 20, 30, 60},
	},
	[]string{"parser"}, // "gemini", "sefaz", "manual"
)

// Dashboard: sum by (parser, status) (rate(compras_receipt_processing_total[5m]))
// Alert:     sum(rate(compras_receipt_processing_total{status="error"}[10m])) > 5
var ReceiptProcessingTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Namespace: "compras",
		Subsystem: "receipt",
		Name:      "processing_total",
		Help:      "Total de cupons processados categorizados por mecanismo de extração e status.",
	},
	[]string{"parser", "status"}, // status: "success", "error"
)

// Dashboard: sum by (type) (rate(compras_errors_total[5m]))
// Alert:     rate(compras_errors_total{type="database"}[5m]) > 0.5
// Alert:     rate(compras_errors_total{type="ai"}[5m]) > 0.5
var ErrorsTotal = promauto.NewCounterVec(
	prometheus.CounterOpts{
		Namespace: "compras",
		Name:      "errors_total",
		Help:      "Total de erros de aplicação categorizados por subsistema.",
	},
	[]string{"type"}, // "database", "auth", "validation", "ai", "external_api"
)

// StartDBMetrics inicia a coleta periódica das estatísticas do pool do PostgreSQL
func StartDBMetrics(ctx context.Context, pool *pgxpool.Pool, interval time.Duration) {
	if pool == nil {
		return
	}

	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()

		var lastAcquires int64
		var lastEmptyAcquires int64

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				stat := pool.Stat()
				DBConnectionsActive.Set(float64(stat.AcquiredConns()))
				DBConnectionsIdle.Set(float64(stat.IdleConns()))
				DBConnectionsMax.Set(float64(stat.MaxConns()))

				currentAcquires := stat.AcquireCount()
				if delta := currentAcquires - lastAcquires; delta > 0 {
					DBAcquireCountTotal.Add(float64(delta))
					lastAcquires = currentAcquires
				}

				currentEmpty := stat.EmptyAcquireCount()
				if delta := currentEmpty - lastEmptyAcquires; delta > 0 {
					DBEmptyAcquireCountTotal.Add(float64(delta))
					lastEmptyAcquires = currentEmpty
				}
			}
		}
	}()
}

// MetricsHandler encapsula o promhttp.Handler para montagem em rotas do Gin
func MetricsHandler() gin.HandlerFunc {
	h := promhttp.Handler()
	return func(c *gin.Context) {
		h.ServeHTTP(c.Writer, c.Request)
	}
}
