package observability

import (
	"cmp"
	"log/slog"
	"os"
	"strconv"
	"strings"
)

// Config centraliza as definições de observabilidade (Logs, Métricas, Traces, Profiling)
type Config struct {
	ServiceName     string
	ServiceVersion  string
	Environment     string
	LogLevel        slog.Level
	LogFormat       string  // "json" ou "text"
	OTLPEndpoint    string  // ex: "localhost:4317" ou "otel-collector:4317"
	OTLPInsecure    bool    // default: true para conexões locais/internas sem TLS
	TraceSampleRate float64 // 0.0 a 1.0 (ex: 1.0 = 100%, 0.1 = 10%)
	PprofEnabled    bool    // Habilita rotas /debug/pprof/*
	PprofUser       string  // Usuário para Basic Auth do pprof
	PprofPassword   string  // Senha para Basic Auth do pprof
	MetricsUser     string  // Usuário para Basic Auth de /metrics (padrão: "prometheus")
	MetricsPassword string  // Senha para Basic Auth de /metrics (obrigatória em produção)
}

// LoadConfigFromEnv carrega a configuração de observabilidade a partir de variáveis de ambiente
func LoadConfigFromEnv() *Config {
	serviceName := cmp.Or(os.Getenv("OTEL_SERVICE_NAME"), os.Getenv("SERVICE_NAME"), "compras-residenciais")
	serviceVersion := cmp.Or(os.Getenv("SERVICE_VERSION"), "1.0.0")
	environment := cmp.Or(os.Getenv("APP_ENV"), os.Getenv("ENV"), "development")
	if os.Getenv("GIN_MODE") == "release" && environment == "development" {
		environment = "production"
	}

	// Nível de log: padrão INFO em produção, DEBUG em desenvolvimento
	logLevelStr := strings.ToUpper(cmp.Or(os.Getenv("LOG_LEVEL"), ""))
	var logLevel slog.Level
	switch logLevelStr {
	case "DEBUG":
		logLevel = slog.LevelDebug
	case "INFO":
		logLevel = slog.LevelInfo
	case "WARN", "WARNING":
		logLevel = slog.LevelWarn
	case "ERROR":
		logLevel = slog.LevelError
	default:
		if environment == "production" {
			logLevel = slog.LevelInfo
		} else {
			logLevel = slog.LevelDebug
		}
	}

	// Formato de log: "json" para produção, "text" para dev local
	logFormat := strings.ToLower(cmp.Or(os.Getenv("LOG_FORMAT"), ""))
	if logFormat == "" {
		if environment == "production" {
			logFormat = "json"
		} else {
			logFormat = "text"
		}
	}

	otlpEndpoint := os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT")
	otlpInsecure := true
	if insecureStr := os.Getenv("OTEL_EXPORTER_OTLP_INSECURE"); insecureStr != "" {
		otlpInsecure = insecureStr != "false"
	}

	// Taxa de amostragem de traces: padrão 1.0 (100%) em dev/staging, 0.2 em prod
	sampleRate := 1.0
	if rateStr := os.Getenv("OTEL_TRACE_SAMPLE_RATE"); rateStr != "" {
		if parsed, err := strconv.ParseFloat(rateStr, 64); err == nil && parsed >= 0 && parsed <= 1.0 {
			sampleRate = parsed
		}
	} else if environment == "production" {
		sampleRate = 0.2 // Amostragem padrão de 20% em produção para economia de custos
	}

	// Sem senha padrão: o dump de memória do pprof pode conter o JWT_SECRET, então só liga com PPROF_PASSWORD definido
	pprofUser := cmp.Or(os.Getenv("PPROF_USER"), "admin")
	pprofPassword := os.Getenv("PPROF_PASSWORD")
	pprofEnabled := (os.Getenv("PPROF_ENABLED") == "true" || environment == "development") && pprofPassword != ""

	metricsUser := cmp.Or(os.Getenv("METRICS_USER"), "prometheus")
	metricsPassword := os.Getenv("METRICS_PASSWORD")

	return &Config{
		ServiceName:     serviceName,
		ServiceVersion:  serviceVersion,
		Environment:     environment,
		LogLevel:        logLevel,
		LogFormat:       logFormat,
		OTLPEndpoint:    otlpEndpoint,
		OTLPInsecure:    otlpInsecure,
		TraceSampleRate: sampleRate,
		PprofEnabled:    pprofEnabled,
		PprofUser:       pprofUser,
		PprofPassword:   pprofPassword,
		MetricsUser:     metricsUser,
		MetricsPassword: metricsPassword,
	}
}
