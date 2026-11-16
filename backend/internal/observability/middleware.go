package observability

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/propagation"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
)

// ObservabilityMiddleware combina rastreamento distribuído OpenTelemetry,
// métricas agregadas Prometheus e logs estruturados slog em um único interceptador de alto desempenho.
func ObservabilityMiddleware(serviceName string) gin.HandlerFunc {
	tracer := otel.Tracer(serviceName)

	return func(c *gin.Context) {
		start := time.Now()

		// 1. Extração do contexto de propagação W3C (TraceContext / Baggage)
		ctx := otel.GetTextMapPropagator().Extract(c.Request.Context(), propagation.HeaderCarrier(c.Request.Header))

		// 2. Garante identificador único de requisição (Request-ID)
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.NewString()
		}
		c.Header("X-Request-ID", requestID)

		// 3. Inicia o span OpenTelemetry do servidor HTTP
		spanName := fmt.Sprintf("%s %s", c.Request.Method, c.FullPath())
		if c.FullPath() == "" {
			spanName = fmt.Sprintf("%s %s", c.Request.Method, c.Request.URL.Path)
		}

		ctx, span := tracer.Start(
			ctx,
			spanName,
			trace.WithSpanKind(trace.SpanKindServer),
			trace.WithAttributes(
				semconv.HTTPRequestMethodKey.String(c.Request.Method),
				semconv.URLPath(c.Request.URL.Path),
				semconv.ClientAddress(c.ClientIP()),
				semconv.UserAgentOriginal(c.Request.UserAgent()),
				attribute.String("http.request_id", requestID),
			),
		)
		defer span.End()

		// 4. Injeta Trace ID no cabeçalho de resposta para depuração ponta a ponta
		if spanCtx := span.SpanContext(); spanCtx.IsValid() {
			c.Header("X-Trace-ID", spanCtx.TraceID().String())
		}

		// Atualiza o contexto da requisição com o span e trace propagados
		c.Request = c.Request.WithContext(ctx)

		// 5. Métrica de requisições em voo (Gauge)
		HTTPInFlightRequests.Inc()
		defer HTTPInFlightRequests.Dec()

		// Executa os manipuladores subsequentes
		c.Next()

		// 6. Registro de Métricas após finalização da rota
		durationSec := time.Since(start).Seconds()
		durationMs := time.Since(start).Milliseconds()
		status := c.Writer.Status()
		statusStr := strconv.Itoa(status)

		// PREVENÇÃO DE ALTA CARDINALIDADE:
		// Usa o padrão de rota do Gin (ex: "/api/v1/users/:id") em vez do path literal com IDs dinâmicos
		routePattern := c.FullPath()
		if routePattern == "" {
			if status == http.StatusNotFound {
				routePattern = "not_found"
			} else {
				routePattern = "unmatched"
			}
		}

		span.SetAttributes(semconv.HTTPResponseStatusCode(status))

		// Atualiza contadores e histogramas Prometheus
		HTTPRequestsTotal.WithLabelValues(c.Request.Method, routePattern, statusStr).Inc()
		HTTPRequestDuration.WithLabelValues(c.Request.Method, routePattern, statusStr).Observe(durationSec)
		if size := c.Writer.Size(); size > 0 {
			HTTPResponseSizeBytes.WithLabelValues(c.Request.Method, routePattern).Observe(float64(size))
		}

		// 7. Registro de erros no Span OTel se houver falha
		if len(c.Errors) > 0 {
			for _, err := range c.Errors {
				span.RecordError(err.Err)
			}
			span.SetStatus(codes.Error, c.Errors.String())
		} else if status >= http.StatusInternalServerError {
			span.SetStatus(codes.Error, fmt.Sprintf("HTTP %d", status))
		}

		// 8. Log Estruturado com slog correlacionado com TraceID e SpanID
		logAttrs := []any{
			slog.String("request_id", requestID),
			slog.String("method", c.Request.Method),
			slog.String("path", c.Request.URL.Path),
			slog.String("route", routePattern),
			slog.Int("status", status),
			slog.Int64("duration_ms", durationMs),
			slog.String("client_ip", c.ClientIP()),
			slog.Int("bytes", c.Writer.Size()),
		}

		if status >= http.StatusInternalServerError {
			var errDetail string
			if len(c.Errors) > 0 {
				errDetail = c.Errors.String()
			} else {
				errDetail = fmt.Sprintf("HTTP %d error", status)
			}
			logAttrs = append(logAttrs, slog.String("error", errDetail))
			slog.ErrorContext(ctx, "HTTP request failed", logAttrs...)
		} else if status >= http.StatusBadRequest {
			slog.WarnContext(ctx, "HTTP request client error", logAttrs...)
		} else {
			slog.InfoContext(ctx, "HTTP request completed", logAttrs...)
		}
	}
}
