package observability

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Observability gerencia o ciclo de vida dos sinais de observabilidade da aplicação
type Observability struct {
	cfg            *Config
	logger         *slog.Logger
	shutdownTracer func(context.Context) error
}

// Setup inicializa os subsistemas de Logging estruturado, OpenTelemetry Tracing e Prometheus Metrics
func Setup(ctx context.Context, cfg *Config) (*Observability, error) {
	if cfg == nil {
		cfg = LoadConfigFromEnv()
	}

	// 1. Inicializa o Logger Estruturado slog
	logger := initLogger(cfg)
	slog.Info("observability: subsistema de log estruturado inicializado",
		"level", cfg.LogLevel.String(),
		"format", cfg.LogFormat,
		"env", cfg.Environment,
	)

	// 2. Inicializa o Tracer OpenTelemetry
	shutdownTracer, err := initTracer(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("observability: falha ao inicializar tracer: %w", err)
	}

	obs := &Observability{
		cfg:            cfg,
		logger:         logger,
		shutdownTracer: shutdownTracer,
	}

	return obs, nil
}

// Middleware retorna o interceptador HTTP para rastreamento, métricas e logs do Gin
func (o *Observability) Middleware() gin.HandlerFunc {
	return ObservabilityMiddleware(o.cfg.ServiceName)
}

// RegisterRoutes monta as rotas /metrics e /debug/pprof (se habilitadas) no servidor Gin
func (o *Observability) RegisterRoutes(r *gin.Engine) {
	// Em produção, /metrics só fica disponível quando protegido por METRICS_PASSWORD;
	// em desenvolvimento/testes locais, permanece aberto para o Prometheus do docker-compose.
	if o.cfg.MetricsPassword != "" {
		user := cmp.Or(o.cfg.MetricsUser, "prometheus")
		r.GET("/metrics", gin.BasicAuth(gin.Accounts{user: o.cfg.MetricsPassword}), MetricsHandler())
	} else if o.cfg.Environment != "production" {
		r.GET("/metrics", MetricsHandler())
	} else {
		slog.Info("observability: rota /metrics desabilitada em produção (defina METRICS_PASSWORD para habilitar com Basic Auth)")
	}

	// Endpoints de profiling pprof (se habilitados no ambiente)
	if o.cfg.PprofEnabled {
		RegisterPprofRoutes(r, o.cfg.PprofUser, o.cfg.PprofPassword)
	}
}

// TrackDBPool ativa a observabilidade periódica das métricas de conexão do pgxpool
func (o *Observability) TrackDBPool(ctx context.Context, pool *pgxpool.Pool) {
	StartDBMetrics(ctx, pool, 5*time.Second)
	slog.Info("observability: métricas do pool PostgreSQL ativadas com intervalo de 5s")
}

// Shutdown realiza o encerramento gracioso dos exportadores e buffers
func (o *Observability) Shutdown(ctx context.Context) error {
	slog.Info("observability: finalizando coletores e exportadores...")
	if o.shutdownTracer != nil {
		if err := o.shutdownTracer(ctx); err != nil {
			return fmt.Errorf("observability: erro ao encerrar tracer provider: %w", err)
		}
	}
	slog.Info("observability: subsistemas finalizados com sucesso")
	return nil
}
