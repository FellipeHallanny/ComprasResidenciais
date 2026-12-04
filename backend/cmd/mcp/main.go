package main

import (
	"context"
	"log"
	"time"

	geminiAdapter "ComprasResidenciais/internal/adapters/ai/gemini"
	cnpjAdapter "ComprasResidenciais/internal/adapters/cnpj/opencnpj"
	mcpServer "ComprasResidenciais/internal/adapters/handlers/mcp"
	pgRepo "ComprasResidenciais/internal/adapters/repositories/postgres"
	sefazAdapter "ComprasResidenciais/internal/adapters/sefaz"
	"ComprasResidenciais/internal/config"
	"ComprasResidenciais/internal/core/ports"
	"ComprasResidenciais/internal/core/services"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

func main() {
	cfg := config.LoadConfig()
	ctx := context.Background()

	// 1. Conexão com o Banco de Dados
	poolConfig, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("Unable to parse DATABASE_URL: %v", err)
	}
	poolConfig.MaxConns = 10
	poolConfig.MinConns = 2
	poolConfig.MaxConnLifetime = 1 * time.Hour
	poolConfig.ConnConfig.ConnectTimeout = 5 * time.Second

	poolConfig.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		return pgxvec.RegisterTypes(ctx, conn)
	}

	pool, err := pgxpool.NewWithConfig(ctx, poolConfig)
	if err != nil {
		log.Fatalf("Unable to connect to database pool: %v", err)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		log.Printf("Warning: Database ping failed: %v", err)
	}

	// 2. Repositórios
	userRepository := pgRepo.NewUserRepository(pool)
	storeRepository := pgRepo.NewStoreRepository(pool)
	productRepository := pgRepo.NewCanonicalProductRepository(pool)
	purchaseRepository := pgRepo.NewPurchaseRepository(pool)

	// 3. Provedores de IA e Fiscais
	var gemini *geminiAdapter.GeminiAdapter
	if cfg.GeminiAPIKey != "" {
		g, err := geminiAdapter.NewGeminiAdapter(ctx, cfg.GeminiAPIKey, cfg.GeminiModel)
		if err == nil {
			gemini = g
		}
	}

	var parser ports.ReceiptParser
	var embedder ports.EmbeddingProvider
	if gemini != nil {
		parser = gemini
		embedder = gemini
	}

	sefaz := sefazAdapter.NewSefazAdapter(cfg.SefazCertPath, cfg.SefazCertPassword)

	// 4. Casos de Uso / Domínio
	purchaseService := services.NewPurchaseService(
		purchaseRepository,
		productRepository,
		storeRepository,
		userRepository,
		parser,
		sefaz,
		embedder,
	)
	// Mesmo comportamento da API: compras confirmadas aqui atualizam a despensa e completam a loja pelo CNPJ
	// (sem notificador: alertas do Telegram são enviados só pelo servidor principal)
	purchaseService.SetPantryService(services.NewPantryService(pgRepo.NewPantryRepository(pool), nil))
	purchaseService.SetCNPJService(cnpjAdapter.NewClient())
	analyticsService := services.NewAnalyticsService(purchaseRepository, productRepository, embedder)
	userService := services.NewUserService(userRepository)

	// 5. Servidor MCP via STDIO
	server := mcpServer.NewMCPServer(
		purchaseService,
		analyticsService,
		userService,
		storeRepository,
	)

	if err := server.ServeSTDIO(); err != nil {
		log.Fatalf("MCP Server error: %v", err)
	}
}
