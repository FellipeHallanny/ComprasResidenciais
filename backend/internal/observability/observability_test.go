package observability

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"go.opentelemetry.io/otel"
)

func TestObservabilitySetupAndLogger(t *testing.T) {
	ctx := context.Background()
	cfg := &Config{
		ServiceName:     "test-service",
		ServiceVersion:  "0.1.0",
		Environment:     "test",
		LogLevel:        slog.LevelDebug,
		LogFormat:       "json",
		TraceSampleRate: 1.0,
	}

	obs, err := Setup(ctx, cfg)
	if err != nil {
		t.Fatalf("Setup falhou: %v", err)
	}
	defer func() {
		_ = obs.Shutdown(ctx)
	}()

	// Testa se o logger global foi inicializado
	if slog.Default() == nil {
		t.Fatal("slog.Default() é nil")
	}

	// Testa correlação de traces no logger
	var buf bytes.Buffer
	handler := newTraceCorrelationHandler(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	testLogger := slog.New(handler)

	tracer := otel.Tracer("test-tracer")
	ctxWithSpan, span := tracer.Start(ctx, "test-span")
	defer span.End()

	testLogger.InfoContext(ctxWithSpan, "teste de mensagem", slog.String("chave", "valor"))

	var logEntry map[string]any
	if err := json.Unmarshal(buf.Bytes(), &logEntry); err != nil {
		t.Fatalf("Log não é um JSON válido: %v, conteudo: %s", err, buf.String())
	}

	if logEntry["msg"] != "teste de mensagem" {
		t.Errorf("Esperado msg 'teste de mensagem', obtido '%v'", logEntry["msg"])
	}

	if logEntry["trace_id"] == nil || logEntry["trace_id"] == "" {
		t.Errorf("Esperado trace_id no log estruturado, obtido '%v'", logEntry["trace_id"])
	}
}

func TestObservabilityMiddlewareAndMetrics(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()

	ctx := context.Background()
	obs, err := Setup(ctx, &Config{
		ServiceName:     "test-app",
		ServiceVersion:  "1.0.0",
		Environment:     "test",
		LogLevel:        slog.LevelInfo,
		LogFormat:       "json",
		TraceSampleRate: 1.0,
		PprofEnabled:    true,
		PprofUser:       "admin",
		PprofPassword:   "secret",
	})
	if err != nil {
		t.Fatalf("Setup falhou: %v", err)
	}
	defer func() {
		_ = obs.Shutdown(ctx)
	}()

	router.Use(obs.Middleware())
	obs.RegisterRoutes(router)

	router.GET("/api/v1/test/:id", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{"status": "ok", "id": c.Param("id")})
	})

	// Testa rota da aplicação
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/test/123", nil)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("Esperado status 200, recebido %d", w.Code)
	}

	if w.Header().Get("X-Request-ID") == "" {
		t.Error("Cabeçalho X-Request-ID não foi preenchido")
	}

	if w.Header().Get("X-Trace-ID") == "" {
		t.Error("Cabeçalho X-Trace-ID não foi preenchido")
	}

	// Testa rota /metrics
	wMetrics := httptest.NewRecorder()
	reqMetrics, _ := http.NewRequest(http.MethodGet, "/metrics", nil)
	router.ServeHTTP(wMetrics, reqMetrics)

	if wMetrics.Code != http.StatusOK {
		t.Fatalf("Esperado status 200 em /metrics, recebido %d", wMetrics.Code)
	}

	body := wMetrics.Body.String()
	if !bytes.Contains([]byte(body), []byte("compras_http_requests_total")) {
		t.Errorf("Métrica compras_http_requests_total não encontrada em /metrics")
	}

	// Testa endpoint pprof protegido por Basic Auth
	wPprof := httptest.NewRecorder()
	reqPprof, _ := http.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	router.ServeHTTP(wPprof, reqPprof)
	if wPprof.Code != http.StatusUnauthorized {
		t.Fatalf("Esperado 401 Unauthorized para pprof sem credenciais, recebido %d", wPprof.Code)
	}

	// Testa com credenciais corretas
	wPprofAuth := httptest.NewRecorder()
	reqPprofAuth, _ := http.NewRequest(http.MethodGet, "/debug/pprof/", nil)
	reqPprofAuth.SetBasicAuth("admin", "secret")
	router.ServeHTTP(wPprofAuth, reqPprofAuth)
	if wPprofAuth.Code != http.StatusOK {
		t.Fatalf("Esperado 200 OK para pprof com credenciais, recebido %d", wPprofAuth.Code)
	}
}

func TestObservabilityMetricsProtectionInProduction(t *testing.T) {
	gin.SetMode(gin.TestMode)
	ctx := context.Background()

	t.Run("desabilitado em producao sem METRICS_PASSWORD", func(t *testing.T) {
		obs, err := Setup(ctx, &Config{
			ServiceName: "test-prod",
			Environment: "production",
			LogLevel:    slog.LevelInfo,
			LogFormat:   "json",
		})
		if err != nil {
			t.Fatalf("Setup falhou: %v", err)
		}
		defer func() { _ = obs.Shutdown(ctx) }()

		r := gin.New()
		obs.RegisterRoutes(r)

		w := httptest.NewRecorder()
		req, _ := http.NewRequest(http.MethodGet, "/metrics", nil)
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("esperado 404 para /metrics em produção sem senha, obtido %d", w.Code)
		}
	})

	t.Run("protegido por Basic Auth em producao com METRICS_PASSWORD", func(t *testing.T) {
		obs, err := Setup(ctx, &Config{
			ServiceName:     "test-prod",
			Environment:     "production",
			LogLevel:        slog.LevelInfo,
			LogFormat:       "json",
			MetricsPassword: "metrics-secret",
		})
		if err != nil {
			t.Fatalf("Setup falhou: %v", err)
		}
		defer func() { _ = obs.Shutdown(ctx) }()

		r := gin.New()
		obs.RegisterRoutes(r)

		wNoAuth := httptest.NewRecorder()
		reqNoAuth, _ := http.NewRequest(http.MethodGet, "/metrics", nil)
		r.ServeHTTP(wNoAuth, reqNoAuth)
		if wNoAuth.Code != http.StatusUnauthorized {
			t.Fatalf("esperado 401 sem credenciais, obtido %d", wNoAuth.Code)
		}

		wAuth := httptest.NewRecorder()
		reqAuth, _ := http.NewRequest(http.MethodGet, "/metrics", nil)
		reqAuth.SetBasicAuth("prometheus", "metrics-secret")
		r.ServeHTTP(wAuth, reqAuth)
		if wAuth.Code != http.StatusOK {
			t.Fatalf("esperado 200 com Basic Auth válido, obtido %d", wAuth.Code)
		}
	})
}
