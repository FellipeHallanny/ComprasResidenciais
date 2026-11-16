package observability

import (
	"context"
	"io"
	"log/slog"
	"os"

	"go.opentelemetry.io/otel/trace"
)

// traceCorrelationHandler injeta automaticamente trace_id e span_id nos logs
// quando um span OpenTelemetry ativo estiver presente no contexto.
type traceCorrelationHandler struct {
	inner slog.Handler
}

func newTraceCorrelationHandler(inner slog.Handler) slog.Handler {
	return &traceCorrelationHandler{inner: inner}
}

func (h *traceCorrelationHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *traceCorrelationHandler) Handle(ctx context.Context, r slog.Record) error {
	if ctx != nil {
		span := trace.SpanFromContext(ctx)
		if span.SpanContext().IsValid() {
			spanCtx := span.SpanContext()
			r.AddAttrs(
				slog.String("trace_id", spanCtx.TraceID().String()),
				slog.String("span_id", spanCtx.SpanID().String()),
			)
		}
	}
	return h.inner.Handle(ctx, r)
}

func (h *traceCorrelationHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &traceCorrelationHandler{inner: h.inner.WithAttrs(attrs)}
}

func (h *traceCorrelationHandler) WithGroup(name string) slog.Handler {
	return &traceCorrelationHandler{inner: h.inner.WithGroup(name)}
}

// initLogger configura o logger global slog estruturado com correlação de traces
func initLogger(cfg *Config) *slog.Logger {
	var output io.Writer = os.Stdout
	if cfg.Environment != "production" {
		output = os.Stderr
	}

	opts := &slog.HandlerOptions{
		Level:     cfg.LogLevel,
		AddSource: cfg.LogLevel <= slog.LevelDebug,
	}

	var baseHandler slog.Handler
	if cfg.LogFormat == "json" {
		baseHandler = slog.NewJSONHandler(output, opts)
	} else {
		baseHandler = slog.NewTextHandler(output, opts)
	}

	// Encapsula com correlação de traces
	handler := newTraceCorrelationHandler(baseHandler)
	logger := slog.New(handler)

	// Define como logger padrão da aplicação
	slog.SetDefault(logger)
	return logger
}

// L retorna um logger contextualizado caso precise de enriquecimento específico
func L(ctx context.Context) *slog.Logger {
	return slog.Default()
}
