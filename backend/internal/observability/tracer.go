package observability

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.26.0"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var defaultTracer trace.Tracer

// Tracer retorna o tracer padrão da aplicação
func Tracer(name ...string) trace.Tracer {
	if len(name) > 0 && name[0] != "" {
		return otel.Tracer(name[0])
	}
	if defaultTracer != nil {
		return defaultTracer
	}
	return otel.Tracer("compras-residenciais")
}

// initTracer inicializa o OpenTelemetry SDK TracerProvider e TextMapPropagator
func initTracer(ctx context.Context, cfg *Config) (func(context.Context) error, error) {
	// Propagador W3C padrão (TraceContext + Baggage)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	res, err := resource.New(ctx,
		resource.WithAttributes(
			semconv.ServiceNameKey.String(cfg.ServiceName),
			semconv.ServiceVersionKey.String(cfg.ServiceVersion),
			semconv.DeploymentEnvironmentKey.String(cfg.Environment),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("observability: falha ao criar resource OTel: %w", err)
	}

	sampler := sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.TraceSampleRate))

	var tracerProvider *sdktrace.TracerProvider

	if cfg.OTLPEndpoint != "" {
		// Conecta ao OTLP collector via gRPC
		var grpcOpts []otlptracegrpc.Option
		grpcOpts = append(grpcOpts, otlptracegrpc.WithEndpoint(cfg.OTLPEndpoint))
		if cfg.OTLPInsecure {
			grpcOpts = append(grpcOpts,
				otlptracegrpc.WithInsecure(),
				otlptracegrpc.WithDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())),
			)
		}
		grpcOpts = append(grpcOpts, otlptracegrpc.WithTimeout(5*time.Second))

		exporter, err := otlptracegrpc.New(ctx, grpcOpts...)
		if err != nil {
			slog.Warn("observability: não foi possível conectar ao OTLP exporter, utilizando tracer local",
				"endpoint", cfg.OTLPEndpoint,
				"error", err,
			)
			tracerProvider = sdktrace.NewTracerProvider(
				sdktrace.WithSampler(sampler),
				sdktrace.WithResource(res),
			)
		} else {
			tracerProvider = sdktrace.NewTracerProvider(
				sdktrace.WithBatcher(exporter),
				sdktrace.WithSampler(sampler),
				sdktrace.WithResource(res),
			)
			slog.Info("observability: exportador OTel OTLP gRPC configurado com sucesso",
				"endpoint", cfg.OTLPEndpoint,
				"sample_rate", cfg.TraceSampleRate,
			)
		}
	} else {
		// Sem endpoint OTLP: tracer provider ativo em memória (útil para desenvolvimento local e geração de trace_id correlacionado nos logs)
		tracerProvider = sdktrace.NewTracerProvider(
			sdktrace.WithSampler(sampler),
			sdktrace.WithResource(res),
		)
		slog.Debug("observability: OTLP endpoint não configurado, traces serão gerados para correlação local")
	}

	otel.SetTracerProvider(tracerProvider)
	defaultTracer = tracerProvider.Tracer(cfg.ServiceName)

	shutdown := func(shutdownCtx context.Context) error {
		if tracerProvider != nil {
			return tracerProvider.Shutdown(shutdownCtx)
		}
		return nil
	}

	return shutdown, nil
}
