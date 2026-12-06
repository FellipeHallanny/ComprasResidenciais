package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "ComprasResidenciais/docs"
	geminiAdapter "ComprasResidenciais/internal/adapters/ai/gemini"
	cepAdapter "ComprasResidenciais/internal/adapters/cep/viacep"
	cnpjAdapter "ComprasResidenciais/internal/adapters/cnpj/opencnpj"
	httpHandler "ComprasResidenciais/internal/adapters/handlers/http"
	telegramHandler "ComprasResidenciais/internal/adapters/handlers/telegram"
	pgRepo "ComprasResidenciais/internal/adapters/repositories/postgres"
	sefazAdapter "ComprasResidenciais/internal/adapters/sefaz"
	"ComprasResidenciais/internal/config"
	"ComprasResidenciais/internal/core/ports"
	"ComprasResidenciais/internal/core/services"
	"ComprasResidenciais/internal/observability"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
	swaggerFiles "github.com/swaggo/files"
	ginSwagger "github.com/swaggo/gin-swagger"
)

// @title           Pechincha API
// @version         1.0
// @description     API RESTful do Pechincha — Inteligência e economia em compras residenciais com IA Gemini Multimodal, busca semântica pgvector e integração com NFC-e SEFAZ.
// @termsOfService  http://swagger.io/terms/

// @contact.name   Suporte Pechincha
// @contact.email  contato@pechincha.app

// @license.name  MIT
// @license.url   https://opensource.org/licenses/MIT

// @host      localhost:8080
// @BasePath  /api/v1

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Digite "Bearer " seguido do token JWT recebido no login (ex: Bearer eyJhbGci...).
func main() {
	cfg := config.LoadConfig()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 1. Inicialização do subsistema unificado de Observabilidade (Logs slog, Tracing OTel, Métricas Prometheus e pprof)
	obs, err := observability.Setup(ctx, cfg.Observability)
	if err != nil {
		slog.Error("Falha crítica ao inicializar módulo de observabilidade", "error", err)
		os.Exit(1)
	}

	// 2. Conexão otimizada com o pool do PostgreSQL
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		slog.Error("Unable to parse DATABASE_URL", "error", err)
		os.Exit(1)
	}
	poolConfig.MaxConns = 25
	poolConfig.MinConns = 5
	poolConfig.MaxConnLifetime = 1 * time.Hour
	poolConfig.MaxConnIdleTime = 15 * time.Minute  // Recicla conexões ociosas acima de MinConns
	poolConfig.HealthCheckPeriod = 1 * time.Minute // Detecta e remove conexões zumbis
	poolConfig.ConnConfig.ConnectTimeout = 5 * time.Second

	// Garante que 100% das conexões criadas no pool registrem os codecs do pgvector
	// mesmo em bancos recém-criados onde a extensão vector ainda não foi habilitada.
	poolConfig.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		if err := pgxvec.RegisterTypes(ctx, conn); err != nil {
			// Em banco novo, conexões simultâneas disputam o CREATE EXTENSION; quem perde
			// recebe duplicate key, mas a extensão já existe, então registra de novo mesmo assim.
			_, extErr := conn.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS vector;`)
			if err := pgxvec.RegisterTypes(ctx, conn); err != nil {
				return fmt.Errorf("register pgvector types: %w (create extension: %v)", err, extErr)
			}
			return nil
		}
		return nil
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		slog.Error("Unable to connect to database pool", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		slog.Warn("Warning: Database ping failed (continuing startup)", "error", err)
	} else {
		slog.Info("Database connection established successfully.")
		// Executa migrações automáticas incrementais / esquema inicial
		if err := pgRepo.RunAutoMigrations(ctx, pool); err != nil {
			slog.Warn("Warning: Auto migrations failed", "error", err)
		}
	}

	// Ativa telemetria e métricas em tempo real do pool do PostgreSQL
	obs.TrackDBPool(ctx, pool)

	// 3. Instanciação dos Repositórios (Driven Adapters)
	userRepository := pgRepo.NewUserRepository(pool)
	storeRepository := pgRepo.NewStoreRepository(pool)
	productRepository := pgRepo.NewCanonicalProductRepository(pool)
	purchaseRepository := pgRepo.NewPurchaseRepository(pool)

	// 4. Provedores de IA e Fiscais
	var gemini *geminiAdapter.GeminiAdapter
	if cfg.GeminiAPIKey != "" {
		g, err := geminiAdapter.NewGeminiAdapter(ctx, cfg.GeminiAPIKey, cfg.GeminiModel)
		if err != nil {
			slog.Warn("Warning: failed to initialize Gemini adapter", "error", err)
		} else {
			gemini = g
			slog.Info("Gemini Multimodal & Embeddings Adapter initialized.", "model", cfg.GeminiModel)
		}
	} else {
		slog.Info("Notice: GEMINI_API_KEY not set. Multimodal vision and semantic embeddings will be mock/disabled.")
	}

	var parser ports.ReceiptParser
	var embedder ports.EmbeddingProvider
	if gemini != nil {
		parser = gemini
		embedder = gemini
	}

	sefaz := sefazAdapter.NewSefazAdapter(cfg.SefazCertPath, cfg.SefazCertPassword)

	// 5. Casos de Uso / Domínio (Core Services)
	pantryRepository := pgRepo.NewPantryRepository(pool)

	purchaseService := services.NewPurchaseService(
		purchaseRepository,
		productRepository,
		storeRepository,
		userRepository,
		parser,
		sefaz,
		embedder,
	)
	cnpjService := cnpjAdapter.NewClient()
	cepService := cepAdapter.NewClient()
	purchaseService.SetCNPJService(cnpjService)
	analyticsService := services.NewAnalyticsService(purchaseRepository, productRepository, embedder)
	userService := services.NewUserService(userRepository)
	authService := services.NewAuthService(userRepository, cfg.JWTSecret)
	settlementRepository := pgRepo.NewSettlementRepository(pool)
	settlementService := services.NewSettlementService(settlementRepository)

	// 6. Adaptador do Bot do Telegram (se configurado)
	var tgBot *telegramHandler.BotHandler
	if cfg.TelegramBotToken != "" {
		var err error
		tgBot, err = telegramHandler.NewBotHandler(cfg.TelegramBotToken, purchaseService, userService, analyticsService)
		if err != nil {
			slog.Warn("Falha ao inicializar o Bot do Telegram", "error", err)
		} else {
			go func() {
				if err := tgBot.Start(ctx); err != nil {
					slog.Error("Erro na execução do Bot do Telegram", "error", err)
				}
			}()
			slog.Info("Bot do Telegram iniciado em segundo plano com sucesso")
		}
	} else {
		slog.Info("Notice: TELEGRAM_BOT_TOKEN não definido. Bot do Telegram desativado.")
	}

	// Interface só recebe o bot se ele existir: um *BotHandler nil dentro da interface não é nil e dá panic
	var pantryNotifier services.PantryNotifier
	if tgBot != nil {
		pantryNotifier = tgBot
	}
	pantryService := services.NewPantryService(pantryRepository, pantryNotifier)
	purchaseService.SetPantryService(pantryService)
	if tgBot != nil {
		tgBot.SetPantryService(pantryService)
		tgBot.SetSettlementService(settlementService)
	}

	// Recálculo inicial da despensa e Scheduler de alertas preventivos em background
	go func() {
		time.Sleep(3 * time.Second)
		if err := pantryService.RecalculateAllPantryItems(ctx); err != nil {
			slog.Warn("Aviso: falha no recálculo inicial da despensa", "error", err)
		}

		ticker := time.NewTicker(4 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if alerts, err := pantryService.CheckAndDispatchPantryAlerts(ctx); err != nil {
					slog.Error("Erro ao verificar alertas da despensa", "error", err)
				} else if len(alerts) > 0 {
					slog.Info("Alertas preventivos da despensa disparados", "total_alertas", len(alerts))
				}
			}
		}
	}()

	// 7. Adaptador HTTP Gin (Driving Adapter) instrumentado
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	// Não confia em X-Forwarded-For: sem isso o rate limit por IP é burlado com um header falso.
	// shortcut: atrás de um proxy reverso todos os clientes dividem o IP do proxy; nesse caso listar o IP dele aqui.
	if err := router.SetTrustedProxies(nil); err != nil {
		slog.Error("Falha ao configurar proxies confiáveis", "error", err)
		os.Exit(1)
	}
	router.Use(gin.Recovery())
	router.Use(obs.Middleware())
	router.MaxMultipartMemory = 12 << 20 // 12 MB limite de buffer para uploads multipart

	// Registra rotas de observabilidade (/metrics Prometheus e /debug/pprof protegido)
	obs.RegisterRoutes(router)

	// Documentação Interativa Swagger / OpenAPI (desabilitada em produção, salvo SWAGGER_ENABLED=true)
	if cfg.Observability.Environment != "production" || os.Getenv("SWAGGER_ENABLED") == "true" {
		router.GET("/swagger/*any", ginSwagger.WrapHandler(swaggerFiles.Handler))
		router.GET("/docs", func(c *gin.Context) {
			c.Redirect(http.StatusMovedPermanently, "/swagger/index.html")
		})
	}

	handler := httpHandler.NewHTTPHandler(purchaseService, analyticsService, userService, authService, pantryService, settlementService, storeRepository, cnpjService, cepService)
	handler.RegisterRoutes(router)

	// Configuração robusta de timeouts do servidor HTTP
	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,   // Proteção ativa contra Slowloris
		ReadTimeout:       30 * time.Second,  // Tempo de leitura do corpo
		WriteTimeout:      60 * time.Second,  // Tempo de resposta (acomoda visão do Gemini)
		IdleTimeout:       120 * time.Second, // Mantém conexões TCP keep-alive saudáveis
	}

	// Graceful shutdown em background com signal.NotifyContext
	go func() {
		<-ctx.Done()
		slog.Info("Sinal de encerramento recebido. Encerrando servidor HTTP...")

		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer shutdownCancel()

		if err := srv.Shutdown(shutdownCtx); err != nil {
			slog.Error("Erro no encerramento do servidor HTTP", "error", err)
		}
		handler.Close()

		if err := obs.Shutdown(shutdownCtx); err != nil {
			slog.Error("Erro no encerramento da observabilidade", "error", err)
		}
	}()

	slog.Info("Servidor HTTP REST iniciado",
		"port", cfg.Port,
		"url", "http://localhost:"+cfg.Port,
		"swagger", "http://localhost:"+cfg.Port+"/swagger/index.html",
		"metrics", "http://localhost:"+cfg.Port+"/metrics",
	)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("Falha crítica no servidor HTTP", "error", err)
		os.Exit(1)
	}
	slog.Info("Servidor finalizado com sucesso.")
}
