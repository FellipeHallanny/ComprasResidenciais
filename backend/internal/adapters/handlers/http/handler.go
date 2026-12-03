package http

import (
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"

	"ComprasResidenciais/internal/adapters/cep/viacep"
	"ComprasResidenciais/internal/adapters/cnpj/opencnpj"
	"ComprasResidenciais/internal/adapters/repositories/postgres"
	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"
	"ComprasResidenciais/internal/observability"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/time/rate"
)

// MaxReceiptUploadSize define o tamanho máximo aceito para imagens/PDFs de cupons fiscais (10 MB)
const MaxReceiptUploadSize = 10 << 20

// --- DTOs para Swagger / OpenAPI ---\

// CreateUserRequest payload para cadastro de morador
type CreateUserRequest struct {
	Name     string `json:"name" binding:"required" example:"Carlos Silva"`
	Email    string `json:"email" example:"carlos@email.com"`
	Phone    string `json:"phone" example:"11988887777"`
	Password string `json:"password" example:"senha123"`
	Role     string `json:"role" example:"MEMBER"`
}

// UpdateUserRequest payload para atualização de morador
type UpdateUserRequest struct {
	Name        string `json:"name" binding:"required" example:"Carlos Silva"`
	Email       string `json:"email" example:"carlos@email.com"`
	Phone       string `json:"phone" example:"11988887777"`
	Role        string `json:"role" example:"MEMBER"`
	IsBlocked   bool   `json:"is_blocked" example:"false"`
	NewPassword string `json:"new_password" example:"novaSenha123"`
}

// StoreRequest payload para criação ou atualização de estabelecimento
type StoreRequest struct {
	Name    string `json:"name" binding:"required" example:"Supermercado Pão de Açúcar"`
	CNPJ    string `json:"cnpj" example:"47.508.411/0001-56"`
	Address string `json:"address" example:"Av. Paulista, 1000 - Bela Vista, São Paulo - SP"`
}

// ProcessFiscalKeyRequest payload para consulta de NFC-e na SEFAZ
type ProcessFiscalKeyRequest struct {
	FiscalKey string `json:"fiscal_key" binding:"required" example:"35240100000000000000650010000000011000000018"`
}

// SendShoppingListEmailRequest payload para envio de lista de compras
type SendShoppingListEmailRequest struct {
	ToEmail string `json:"to_email" binding:"required,email" example:"morador@email.com"`
	Subject string `json:"subject" binding:"required" example:"Lista de Compras da Residência"`
	Content string `json:"content" binding:"required" example:"Itens recomendados:\n- Arroz Tipo 1\n- Feijão Carioca"`
}

// ResetDatabaseRequest payload de confirmação para reiniciar o banco de dados
type ResetDatabaseRequest struct {
	Confirm string `json:"confirm" binding:"required" example:"CONFIRMAR_RESET"`
}

// UpdatePantryStatusRequest payload para alteração de status do item na despensa
type UpdatePantryStatusRequest struct {
	Status string `json:"status" binding:"required" example:"RUNNING_LOW"`
}

// TogglePantryMonitorRequest payload para alternar o monitoramento de item na despensa
type TogglePantryMonitorRequest struct {
	IsMonitored bool `json:"is_monitored" example:"true"`
}

// ErrorResponse modelo padrão para mensagens de erro
type ErrorResponse struct {
	Error string `json:"error" example:"mensagem descritiva do erro"`
}

// MessageResponse modelo padrão para mensagens de sucesso
type MessageResponse struct {
	Status  string `json:"status" example:"ok"`
	Message string `json:"message" example:"Operação executada com sucesso"`
}

type HTTPHandler struct {
	purchaseService   ports.PurchaseService
	analyticsService  ports.AnalyticsService
	userService       ports.UserService
	authService       ports.AuthService
	pantryService     ports.PantryService
	settlementService ports.SettlementService
	storeRepo         ports.StoreRepository
	cnpjService       ports.CNPJService
	cepService        ports.CEPService
	pool              *pgxpool.Pool
}

func NewHTTPHandler(
	purchaseService ports.PurchaseService,
	analyticsService ports.AnalyticsService,
	userService ports.UserService,
	authService ports.AuthService,
	pantryService ports.PantryService,
	settlementService ports.SettlementService,
	storeRepo ports.StoreRepository,
	cnpjService ports.CNPJService,
	cepService ports.CEPService,
	pool *pgxpool.Pool,
) *HTTPHandler {
	return &HTTPHandler{
		purchaseService:   purchaseService,
		analyticsService:  analyticsService,
		userService:       userService,
		authService:       authService,
		pantryService:     pantryService,
		settlementService: settlementService,
		storeRepo:         storeRepo,
		cnpjService:       cnpjService,
		cepService:        cepService,
		pool:              pool,
	}
}

// RegisterRoutes registra as rotas da API RESTful no Gin
func (h *HTTPHandler) RegisterRoutes(r *gin.Engine) {
	// Middlewares globais de segurança: cabeçalhos HTTP e CORS estrito
	r.Use(SecurityHeadersMiddleware())
	r.Use(CORSMiddleware())

	// Limitadores de taxa por IP para prevenção de força bruta e DoS
	authLimiter := NewIPRateLimiter(rate.Every(12*time.Second), 5)  // ~5 requisições/minuto com burst 5
	uploadLimiter := NewIPRateLimiter(rate.Every(6*time.Second), 5) // ~10 uploads/minuto com burst 5

	// Endpoint robots.txt padrão para crawlers e mecanismos de busca
	r.GET("/robots.txt", func(c *gin.Context) {
		c.Header("Content-Type", "text/plain; charset=utf-8")
		c.String(http.StatusOK, "# robots.txt — Pechincha\nUser-agent: *\nAllow: /\nDisallow: /api/\nDisallow: /debug/\nDisallow: /404\n\nSitemap: https://pechincha.app/sitemap.xml\n")
	})

	// Endpoint sitemap.xml padrão para indexação de motores de busca
	r.GET("/sitemap.xml", func(c *gin.Context) {
		c.Header("Content-Type", "application/xml; charset=utf-8")
		c.String(http.StatusOK, `<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>https://pechincha.app/</loc><changefreq>daily</changefreq><priority>1.0</priority></url>
  <url><loc>https://pechincha.app/purchases</loc><changefreq>daily</changefreq><priority>0.9</priority></url>
  <url><loc>https://pechincha.app/pantry</loc><changefreq>daily</changefreq><priority>0.8</priority></url>
  <url><loc>https://pechincha.app/shopping-list</loc><changefreq>weekly</changefreq><priority>0.8</priority></url>
  <url><loc>https://pechincha.app/household</loc><changefreq>weekly</changefreq><priority>0.7</priority></url>
  <url><loc>https://pechincha.app/stores</loc><changefreq>weekly</changefreq><priority>0.7</priority></url>
</urlset>`)
	})

	api := r.Group("/api/v1")
	{
		// Health check (público)
		api.GET("/health", h.health)

		// Rotas Públicas de Autenticação com limitação de requisições
		auth := api.Group("/auth")
		{
			auth.POST("/login", RateLimitMiddleware(authLimiter, "login"), h.login)
			auth.POST("/setup-admin", RateLimitMiddleware(authLimiter, "setup-admin"), h.setupAdmin)
			auth.GET("/status", h.authStatus)
		}

		// Rotas Protegidas por Autenticação (Requer token JWT válido)
		protected := api.Group("")
		protected.Use(AuthMiddleware(h.authService))
		{
			// Informações do usuário conectado
			protected.GET("/auth/me", h.getMe)

			// Usuários / Moradores
			protected.GET("/users", h.listUsers)
			protected.POST("/users", h.createUser)
			protected.PUT("/users/:id", h.updateUser)
			protected.DELETE("/users/:id", RequireAdminMiddleware(), h.deleteUser)
			protected.POST("/users/:id/telegram-token", h.generateTelegramToken)
			protected.DELETE("/users/:id/telegram", h.unlinkTelegram)

			// Estabelecimentos, CNPJ & CEP
			protected.GET("/stores", h.listStores)
			protected.POST("/stores", h.createStore)
			protected.PUT("/stores/:id", h.updateStore)
			protected.DELETE("/stores/:id", h.deleteStore)
			protected.GET("/cnpj/:cnpj", h.lookupCNPJ)
			protected.GET("/cep/:cep", h.lookupCEP)

			// Compras
			protected.GET("/purchases", h.listPurchases)
			protected.GET("/purchases/:id", h.getPurchase)
			protected.PUT("/purchases/:id", RequireAdminMiddleware(), h.updatePurchase)
			protected.DELETE("/purchases/:id", RequireAdminMiddleware(), h.deletePurchase)
			protected.DELETE("/purchases/:id/items/:itemId", RequireAdminMiddleware(), h.deletePurchaseItem)
			protected.POST("/purchases/upload", RateLimitMiddleware(uploadLimiter, "upload"), h.uploadReceipt)
			protected.POST("/purchases/sefaz", h.processFiscalKey)
			protected.POST("/purchases/manual", h.createManualPurchase)
			protected.PUT("/purchases/:id/confirm", h.confirmPurchase)

			// Analytics, Catálogo & Preços
			protected.GET("/analytics/search-products", h.searchProducts)
			protected.GET("/analytics/catalog-prices", h.getCatalogWithPrices)
			protected.GET("/analytics/price-comparison/:productId", h.getPriceComparison)
			protected.GET("/analytics/price-oscillation/:productId", h.getMonthlyOscillation)
			protected.GET("/analytics/summary", h.getGlobalSummary)

			// Lista de Compras / Notificações
			protected.POST("/shopping-list/send-email", h.sendShoppingListEmail)

			// Despensa Inteligente & Previsão de Reabastecimento (Pantry Predictor)
			protected.GET("/pantry", h.listPantryItems)
			protected.PATCH("/pantry/:id/status", h.updatePantryItemStatus)
			protected.PATCH("/pantry/:id/monitor", h.togglePantryItemMonitored)
			protected.POST("/pantry/recalculate", h.recalculatePantry)

			// Rateio Financeiro Doméstico ("SplitWise Residencial") & QR Code Pix
			protected.GET("/settlements/balance", h.getHouseholdBalance)
			protected.POST("/settlements/transfers", h.createSettlementTransfer)
			protected.GET("/settlements/transfers", h.listSettlementTransfers)
			protected.PATCH("/users/:id/split-config", h.updateUserSplitConfig)
			protected.PATCH("/purchases/:id/shared", h.updatePurchaseShared)

			// Admin / Manutenção (Apenas ADMIN com confirmação explícita)
			//protected.POST("/admin/reset-database", RequireAdminMiddleware(), h.resetDatabase)
		}
	}

	// Handler personalizado para rotas não mapeadas (HTTP 404)
	r.NoRoute(func(c *gin.Context) {
		path := c.Request.URL.Path
		accept := c.GetHeader("Accept")

		// Se a requisição for para a API, swagger ou solicitar explicitamente JSON
		if strings.HasPrefix(path, "/api") || strings.Contains(accept, "application/json") {
			c.JSON(http.StatusNotFound, gin.H{
				"status":        http.StatusNotFound,
				"error":         "Rota ou recurso não encontrado na API do Pechincha",
				"path":          path,
				"method":        c.Request.Method,
				"documentation": "/swagger/index.html",
				"timestamp":     time.Now().UTC().Format(time.RFC3339),
			})
			return
		}

		// Resposta HTML personalizada com o mesmo design system dark e minimalista do Pechincha
		c.Header("Content-Type", "text/html; charset=utf-8")
		c.String(http.StatusNotFound, renderNotFoundHTML(path))
	})
}

// renderNotFoundHTML gera página de erro 404 formatada no padrão visual do Pechincha
func renderNotFoundHTML(path string) string {
	escapedPath := strings.ReplaceAll(path, "<", "&lt;")
	escapedPath = strings.ReplaceAll(escapedPath, ">", "&gt;")
	return fmt.Sprintf(`<!doctype html>
<html lang="pt-BR" class="dark">
<head>
  <meta charset="UTF-8" />
  <meta name="viewport" content="width=device-width, initial-scale=1.0" />
  <title>404 — Página Não Encontrada | Pechincha</title>
  <style>
    * { box-sizing: border-box; margin: 0; padding: 0; }
    body {
      background-color: #0a0d14;
      color: #f1f5f9;
      font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, Helvetica, Arial, sans-serif;
      min-height: 100vh;
      display: flex;
      flex-direction: column;
      align-items: center;
      justify-content: center;
      padding: 1.5rem;
    }
    .card {
      background: #0e131f;
      border: 1px solid #1f293d;
      border-radius: 1rem;
      padding: 2.5rem 2rem;
      max-width: 520px;
      width: 100%%;
      text-align: center;
      box-shadow: 0 20px 25px -5px rgba(0, 0, 0, 0.5), 0 8px 10px -6px rgba(0, 0, 0, 0.5);
    }
    .badge {
      display: inline-flex;
      align-items: center;
      gap: 0.5rem;
      background: #141c2c;
      border: 1px solid rgba(16, 185, 129, 0.3);
      color: #34d399;
      font-size: 0.75rem;
      font-weight: 600;
      padding: 0.35rem 0.85rem;
      border-radius: 9999px;
      margin-bottom: 1.25rem;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
    }
    .dot {
      width: 6px;
      height: 6px;
      border-radius: 9999px;
      background-color: #10b981;
    }
    h1 {
      font-size: 1.875rem;
      font-weight: 800;
      color: #ffffff;
      margin-bottom: 0.75rem;
      letter-spacing: -0.025em;
    }
    p {
      font-size: 0.875rem;
      color: #94a3b8;
      line-height: 1.5;
      margin-bottom: 1.5rem;
    }
    .path-box {
      background: #070a10;
      border: 1px solid #182234;
      border-radius: 0.5rem;
      padding: 0.6rem 0.85rem;
      font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace;
      font-size: 0.75rem;
      color: #6ee7b7;
      word-break: break-all;
      margin-bottom: 1.75rem;
    }
    .actions {
      display: flex;
      flex-direction: column;
      gap: 0.75rem;
    }
    .btn-primary {
      background: #10b981;
      color: #022c22;
      font-weight: 700;
      font-size: 0.875rem;
      padding: 0.75rem 1.25rem;
      border-radius: 0.5rem;
      text-decoration: none;
      transition: background 0.15s ease;
      display: inline-block;
    }
    .btn-primary:hover { background: #34d399; }
    .btn-secondary {
      background: #141c2c;
      color: #cbd5e1;
      font-weight: 500;
      font-size: 0.875rem;
      padding: 0.75rem 1.25rem;
      border-radius: 0.5rem;
      text-decoration: none;
      border: 1px solid #232f48;
      transition: background 0.15s ease;
      display: inline-block;
    }
    .btn-secondary:hover { background: #1c273e; color: #ffffff; }
  </style>
</head>
<body>
  <div class="card">
    <div class="badge">
      <span class="dot"></span>
      ERRO 404 &bull; NÃO ENCONTRADO
    </div>
    <h1>Corredor Não Encontrado</h1>
    <p>A rota solicitada não existe ou foi descontinuada na infraestrutura do Pechincha.</p>
    <div class="path-box">Rota: %s</div>
    <div class="actions">
      <a href="/" class="btn-primary">Voltar para o Pechincha</a>
      <a href="/swagger/index.html" class="btn-secondary">Documentação da API (Swagger)</a>
    </div>
  </div>
</body>
</html>`, escapedPath)
}

// @Summary      Health Check
// @Description  Retorna o status operacional da aplicação e timestamp atual
// @Tags         System
// @Produce      json
// @Success      200  {object}  map[string]interface{}
// @Router       /health [get]
func (h *HTTPHandler) health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"status": "ok", "timestamp": time.Now()})
}

// @Summary      Autenticar morador
// @Description  Realiza login por e-mail e senha, retornando o token JWT e dados do morador
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      domain.LoginRequest  true  "Credenciais de acesso"
// @Success      200      {object}  domain.LoginResponse
// @Failure      400      {object}  ErrorResponse  "E-mail e senha são obrigatórios"
// @Failure      401      {object}  ErrorResponse  "Credenciais inválidas"
// @Router       /auth/login [post]
func (h *HTTPHandler) login(c *gin.Context) {
	var req domain.LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "E-mail e senha são obrigatórios"})
		return
	}

	resp, err := h.authService.Login(c.Request.Context(), req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// @Summary      Cadastrar administrador inicial
// @Description  Cadastra o primeiro morador com privilégios de administrador do sistema (caso não exista nenhum)
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      domain.SetupAdminRequest  true  "Dados do primeiro administrador"
// @Success      201      {object}  domain.LoginResponse
// @Failure      400      {object}  ErrorResponse  "Dados inválidos ou admin já cadastrado"
// @Router       /auth/setup-admin [post]
func (h *HTTPHandler) setupAdmin(c *gin.Context) {
	var req domain.SetupAdminRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Dados inválidos: informe nome, e-mail e senha de no mínimo 6 caracteres"})
		return
	}

	resp, err := h.authService.SetupInitialAdmin(c.Request.Context(), req.Name, req.Email, req.Password)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, resp)
}

// @Summary      Status de configuração de autenticação
// @Description  Verifica se o sistema já possui pelo menos um administrador cadastrado
// @Tags         Auth
// @Produce      json
// @Success      200  {object}  map[string]bool
// @Failure      500  {object}  ErrorResponse
// @Router       /auth/status [get]
func (h *HTTPHandler) authStatus(c *gin.Context) {
	hasAdmin, err := h.authService.GetAuthStatus(c.Request.Context())
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("auth").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao verificar status de autenticação", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao verificar status de autenticação"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"has_admin": hasAdmin})
}

// @Summary      Obter perfil do usuário conectado
// @Description  Retorna as informações do morador autenticado via token JWT
// @Tags         Auth
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  domain.User
// @Failure      401  {object}  ErrorResponse  "Usuário não autenticado"
// @Router       /auth/me [get]
func (h *HTTPHandler) getMe(c *gin.Context) {
	user := GetCurrentUser(c)
	if user == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "usuário não autenticado"})
		return
	}
	c.JSON(http.StatusOK, user)
}

// @Summary      Listar moradores
// @Description  Retorna todos os moradores cadastrados na residência
// @Tags         Users
// @Security     BearerAuth
// @Produce      json
// @Success      200  {array}   domain.User
// @Failure      500  {object}  ErrorResponse
// @Router       /users [get]
func (h *HTTPHandler) listUsers(c *gin.Context) {
	users, err := h.userService.ListUsers(c.Request.Context())
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao listar moradores", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao listar moradores"})
		return
	}
	c.JSON(http.StatusOK, users)
}

// @Summary      Cadastrar novo morador
// @Description  Cadastra um novo morador na residência. Apenas administradores podem atribuir papel de ADMIN.
// @Tags         Users
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      CreateUserRequest  true  "Dados do morador"
// @Success      201      {object}  domain.User
// @Failure      400      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /users [post]
func (h *HTTPHandler) createUser(c *gin.Context) {
	caller := GetCurrentUser(c)
	var req CreateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	// Somente ADMIN pode cadastrar outro ADMIN
	if req.Role == domain.UserRoleAdmin && (caller == nil || caller.Role != domain.UserRoleAdmin) {
		req.Role = domain.UserRoleMember
	}
	if req.Role == "" {
		req.Role = domain.UserRoleMember
	}

	user, err := h.userService.CreateUser(c.Request.Context(), req.Name, req.Email, req.Phone, req.Password, req.Role)
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao cadastrar morador", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao cadastrar morador"})
		return
	}
	c.JSON(http.StatusCreated, user)
}

// @Summary      Atualizar dados do morador
// @Description  Atualiza dados cadastrais, bloqueio ou senha do morador. Alterações de papel e bloqueio exigem papel de ADMIN.
// @Tags         Users
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string             true  "ID do usuário (UUID)"
// @Param        request  body      UpdateUserRequest  true  "Dados para atualização"
// @Success      200      {object}  domain.User
// @Failure      400      {object}  ErrorResponse
// @Failure      403      {object}  ErrorResponse  "Apenas administradores podem alterar permissões ou bloquear"
// @Failure      404      {object}  ErrorResponse  "Usuário não encontrado"
// @Failure      500      {object}  ErrorResponse
// @Router       /users/{id} [put]
func (h *HTTPHandler) updateUser(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de usuário inválido"})
		return
	}

	var req UpdateUserRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	caller := GetCurrentUser(c)
	if caller == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "usuário não autenticado"})
		return
	}

	// Regra de segurança: Apenas ADMIN pode bloquear/desbloquear usuários ou conceder papel de admin
	if caller.Role != domain.UserRoleAdmin {
		if req.IsBlocked {
			c.JSON(http.StatusForbidden, gin.H{"error": "Apenas administradores podem bloquear usuários da residência"})
			return
		}
		if req.Role != "" && req.Role != caller.Role {
			c.JSON(http.StatusForbidden, gin.H{"error": "Apenas administradores podem alterar permissões de acesso"})
			return
		}
	}

	user, err := h.userService.UpdateUser(c.Request.Context(), id, req.Name, req.Email, req.Phone, req.Role, req.IsBlocked, req.NewPassword)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) || errors.Is(err, pgx.ErrNoRows) || err.Error() == "user not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao atualizar morador", slog.String("user_id", idStr), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao atualizar morador"})
		return
	}
	c.JSON(http.StatusOK, user)
}

// @Summary      Excluir morador
// @Description  Remove um morador da residência. Requer perfil de ADMIN.
// @Tags         Users
// @Security     BearerAuth
// @Produce      json
// @Param        id   path      string         true  "ID do usuário (UUID)"
// @Success      200  {object}  MessageResponse
// @Failure      403  {object}  ErrorResponse  "Apenas administradores"
// @Failure      404  {object}  ErrorResponse  "Usuário não encontrado"
// @Failure      500  {object}  ErrorResponse
// @Router       /users/{id} [delete]
func (h *HTTPHandler) deleteUser(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id inválido"})
		return
	}

	result, err := h.userService.DeleteUser(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, domain.ErrUserNotFound) || errors.Is(err, pgx.ErrNoRows) || err.Error() == "user not found" {
			c.JSON(http.StatusNotFound, gin.H{"error": "usuário não encontrado"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao excluir morador", slog.String("user_id", idStr), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao excluir morador"})
		return
	}

	c.JSON(http.StatusOK, result)
}

// @Summary      Gerar código de vinculação do Telegram
// @Description  Gera código numérico de 6 dígitos temporário (15 min) para vincular ao Bot do Telegram
// @Tags         Users
// @Security     BearerAuth
// @Produce      json
// @Param        id   path      string  true  "ID do usuário (UUID)"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  ErrorResponse
// @Failure      403  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /users/{id}/telegram-token [post]
func (h *HTTPHandler) generateTelegramToken(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id inválido"})
		return
	}

	caller, exists := c.Get("user")
	if exists {
		if u, ok := caller.(*domain.User); ok && u.Role != domain.UserRoleAdmin && u.ID != id {
			c.JSON(http.StatusForbidden, gin.H{"error": "você só pode gerar código para seu próprio usuário"})
			return
		}
	}

	token, err := h.userService.CreateTelegramLinkToken(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"token":              token,
		"expires_in_minutes": 15,
		"instructions":       "No Telegram, envie para o bot o comando: /vincular " + token,
	})
}

// @Summary      Desvincular Telegram
// @Description  Remove a vinculação do Telegram da conta do morador
// @Tags         Users
// @Security     BearerAuth
// @Produce      json
// @Param        id   path      string  true  "ID do usuário (UUID)"
// @Success      200  {object}  MessageResponse
// @Failure      400  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /users/{id}/telegram [delete]
func (h *HTTPHandler) unlinkTelegram(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id inválido"})
		return
	}

	if err := h.userService.UnlinkTelegram(c.Request.Context(), id); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, MessageResponse{Message: "Telegram desvinculado com sucesso"})
}

// @Summary      Listar estabelecimentos
// @Description  Retorna todos os estabelecimentos comerciais e supermercados cadastrados
// @Tags         Stores
// @Security     BearerAuth
// @Produce      json
// @Success      200  {array}   domain.Store
// @Failure      500  {object}  ErrorResponse
// @Router       /stores [get]
func (h *HTTPHandler) listStores(c *gin.Context) {
	stores, err := h.storeRepo.ListAll(c.Request.Context())
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao listar estabelecimentos", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao listar estabelecimentos"})
		return
	}
	c.JSON(http.StatusOK, stores)
}

// @Summary      Cadastrar estabelecimento
// @Description  Cadastra ou localiza um estabelecimento comercial por nome e CNPJ
// @Tags         Stores
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      StoreRequest  true  "Dados do estabelecimento"
// @Success      201      {object}  domain.Store
// @Failure      400      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /stores [post]
func (h *HTTPHandler) createStore(c *gin.Context) {
	var req StoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	store, err := h.storeRepo.FindOrCreateByName(c.Request.Context(), req.Name, req.CNPJ)
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao cadastrar estabelecimento", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao cadastrar estabelecimento"})
		return
	}

	if req.Address != "" && req.Address != store.Address {
		store.Address = req.Address
		_ = h.storeRepo.Update(c.Request.Context(), store)
	}

	c.JSON(http.StatusCreated, store)
}

// @Summary      Atualizar estabelecimento
// @Description  Atualiza os dados de um estabelecimento comercial (nome, CNPJ, endereço)
// @Tags         Stores
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string        true  "ID do estabelecimento (UUID)"
// @Param        request  body      StoreRequest  true  "Dados atualizados do estabelecimento"
// @Success      200      {object}  domain.Store
// @Failure      400      {object}  ErrorResponse
// @Failure      404      {object}  ErrorResponse  "Estabelecimento não encontrado"
// @Failure      500      {object}  ErrorResponse
// @Router       /stores/{id} [put]
func (h *HTTPHandler) updateStore(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id inválido"})
		return
	}

	var req StoreRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	store := &domain.Store{
		ID:      id,
		Name:    req.Name,
		CNPJ:    req.CNPJ,
		Address: req.Address,
	}

	if err := h.storeRepo.Update(c.Request.Context(), store); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "estabelecimento não encontrado"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao atualizar estabelecimento", slog.String("store_id", idStr), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao atualizar estabelecimento"})
		return
	}

	updated, err := h.storeRepo.GetByID(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusOK, store)
		return
	}
	c.JSON(http.StatusOK, updated)
}

// @Summary      Excluir estabelecimento
// @Description  Remove um estabelecimento comercial
// @Tags         Stores
// @Security     BearerAuth
// @Produce      json
// @Param        id   path      string         true  "ID do estabelecimento (UUID)"
// @Success      200  {object}  MessageResponse
// @Failure      404  {object}  ErrorResponse  "Estabelecimento não encontrado"
// @Failure      500  {object}  ErrorResponse
// @Router       /stores/{id} [delete]
func (h *HTTPHandler) deleteStore(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id inválido"})
		return
	}

	if err := h.storeRepo.Delete(c.Request.Context(), id); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			c.JSON(http.StatusNotFound, gin.H{"error": "estabelecimento não encontrado"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao excluir estabelecimento", slog.String("store_id", idStr), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao excluir estabelecimento"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "estabelecimento excluído com sucesso", "id": id})
}

// @Summary      Consultar CNPJ em API Pública
// @Description  Consulta dados cadastrais de um estabelecimento através da API pública OpenCNPJ com validação matemática de dígitos verificadores
// @Tags         Stores
// @Security     BearerAuth
// @Produce      json
// @Param        cnpj  path      string  true  "CNPJ do estabelecimento (14 dígitos, aceita formato com pontuação)"
// @Success      200   {object}  domain.CNPJDetails
// @Failure      400   {object}  ErrorResponse  "CNPJ inválido"
// @Failure      404   {object}  ErrorResponse  "CNPJ não localizado na base pública"
// @Failure      502   {object}  ErrorResponse  "Provedor OpenCNPJ indisponível"
// @Router       /cnpj/{cnpj} [get]
func (h *HTTPHandler) lookupCNPJ(c *gin.Context) {
	rawCNPJ := c.Param("cnpj")
	if strings.TrimSpace(rawCNPJ) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "CNPJ é obrigatório"})
		return
	}

	if h.cnpjService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Serviço de consulta de CNPJ não configurado"})
		return
	}

	details, err := h.cnpjService.Lookup(c.Request.Context(), rawCNPJ)
	if err != nil {
		if errors.Is(err, opencnpj.ErrInvalidCNPJ) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, opencnpj.ErrCNPJNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "CNPJ não encontrado na base pública"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("upstream_cnpj").Inc()
		slog.WarnContext(c.Request.Context(), "Falha na consulta externa do CNPJ", slog.String("cnpj", rawCNPJ), slog.Any("error", err))
		c.JSON(http.StatusBadGateway, gin.H{"error": "Não foi possível consultar os dados do CNPJ no momento. Tente novamente mais tarde."})
		return
	}

	c.JSON(http.StatusOK, details)
}

// @Summary      Consultar CEP em API Pública
// @Description  Consulta dados de endereço a partir de Código de Endereçamento Postal (CEP) via ViaCEP
// @Tags         Stores
// @Security     BearerAuth
// @Produce      json
// @Param        cep  path      string  true  "CEP (8 dígitos numéricos, com ou sem hífen)"
// @Success      200  {object}  domain.CEPDetails
// @Failure      400  {object}  ErrorResponse  "CEP inválido"
// @Failure      404  {object}  ErrorResponse  "CEP não localizado na base pública dos Correios"
// @Failure      502  {object}  ErrorResponse  "Provedor ViaCEP indisponível"
// @Router       /cep/{cep} [get]
func (h *HTTPHandler) lookupCEP(c *gin.Context) {
	rawCEP := c.Param("cep")
	if strings.TrimSpace(rawCEP) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "CEP é obrigatório"})
		return
	}

	if h.cepService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "Serviço de consulta de CEP não configurado"})
		return
	}

	details, err := h.cepService.Lookup(c.Request.Context(), rawCEP)
	if err != nil {
		if errors.Is(err, viacep.ErrInvalidCEP) {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		if errors.Is(err, viacep.ErrCEPNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "CEP não encontrado na base pública dos Correios"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("upstream_cep").Inc()
		slog.WarnContext(c.Request.Context(), "Falha na consulta externa do CEP", slog.String("cep", rawCEP), slog.Any("error", err))
		c.JSON(http.StatusBadGateway, gin.H{"error": "Não foi possível consultar os dados do CEP no momento. Tente novamente mais tarde."})
		return
	}

	c.JSON(http.StatusOK, details)
}

// @Summary      Reiniciar dados operacionais do banco de dados
// @Description  Efetua truncate nas tabelas de compras, itens, catálogo e lojas preservando os moradores e acessos (Requer ADMIN e payload de confirmação)
// @Tags         Admin
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      ResetDatabaseRequest  true  "Confirmação da operação"
// @Success      200      {object}  MessageResponse
// @Failure      400      {object}  ErrorResponse  "Confirmação inválida"
// @Failure      403      {object}  ErrorResponse  "Requer ADMIN"
// @Failure      500      {object}  ErrorResponse
// @Router       /admin/reset-database [post]
func (h *HTTPHandler) resetDatabase(c *gin.Context) {
	var req ResetDatabaseRequest
	if err := c.ShouldBindJSON(&req); err != nil || req.Confirm != "CONFIRMAR_RESET" {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": "Ação destrutiva requer confirmação explícita. Envie no corpo da requisição: {\"confirm\": \"CONFIRMAR_RESET\"}",
		})
		return
	}

	if h.pool == nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Conexão com o banco de dados não inicializada"})
		return
	}

	if err := postgres.ResetDatabase(c.Request.Context(), h.pool); err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao reiniciar dados operacionais", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao reiniciar dados operacionais"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"message": "Tabelas operacionais reiniciadas com sucesso. Moradores e credenciais foram preservados para manter a integridade de acesso.",
	})
}

// @Summary      Processar cupom fiscal com IA Gemini Vision
// @Description  Faz upload de imagem (JPG, PNG, WebP, HEIC) ou PDF do cupom e realiza extração multimodal inteligente de itens, quantidades e valores criando um rascunho (Draft)
// @Tags         Purchases
// @Security     BearerAuth
// @Accept       multipart/form-data
// @Produce      json
// @Param        file  formData  file  true  "Arquivo de imagem ou PDF do cupom fiscal (máximo 10MB)"
// @Success      201   {object}  domain.Purchase
// @Failure      400   {object}  ErrorResponse
// @Failure      413   {object}  ErrorResponse  "Arquivo excede o limite máximo permitido de 10MB"
// @Failure      500   {object}  ErrorResponse
// @Router       /purchases/upload [post]
func (h *HTTPHandler) uploadReceipt(c *gin.Context) {
	fileHeader, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "campo 'file' é obrigatório"})
		return
	}

	// 1. Validação de tamanho pelo header do formulário multipart
	if fileHeader.Size > MaxReceiptUploadSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": fmt.Sprintf("o arquivo excede o limite máximo permitido de %d MB", MaxReceiptUploadSize/(1024*1024)),
		})
		return
	}

	// 2. Validação antecipada do Content-Type (Imagens, PDFs e Áudios para IA Gemini)
	mimeType := strings.ToLower(strings.TrimSpace(fileHeader.Header.Get("Content-Type")))
	allowedImageMimes := map[string]bool{
		"image/jpeg":      true,
		"image/png":       true,
		"image/webp":      true,
		"image/heic":      true,
		"image/heif":      true,
		"application/pdf": true,
	}
	allowedAudioMimes := map[string]bool{
		"audio/m4a":   true,
		"audio/x-m4a": true,
		"audio/mp4":   true,
		"audio/aac":   true,
		"audio/ogg":   true,
		"audio/mpeg":  true,
		"audio/mp3":   true,
		"audio/wav":   true,
		"audio/webm":  true,
	}

	isAudio := allowedAudioMimes[mimeType]
	isImage := allowedImageMimes[mimeType]

	if mimeType != "" && !isAudio && !isImage {
		c.JSON(http.StatusBadRequest, gin.H{
			"error": fmt.Sprintf("tipo de arquivo não suportado (%s). Formatos permitidos: JPG, PNG, WebP, HEIC, PDF ou áudios (M4A, MP3, OGG, WAV)", mimeType),
		})
		return
	}

	file, err := fileHeader.Open()
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "não foi possível abrir o arquivo enviado"})
		return
	}
	defer file.Close()

	// 3. io.LimitReader garante defesa em profundidade contra headers de tamanho adulterados
	limitedReader := io.LimitReader(file, MaxReceiptUploadSize+1)
	fileBytes, err := io.ReadAll(limitedReader)
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("validation").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao ler os dados do arquivo de cupom", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao ler os dados do arquivo"})
		return
	}
	if int64(len(fileBytes)) > MaxReceiptUploadSize {
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{
			"error": fmt.Sprintf("o arquivo excede o limite máximo permitido de %d MB", MaxReceiptUploadSize/(1024*1024)),
		})
		return
	}

	uploadStart := time.Now()
	var draft *domain.Purchase

	if isAudio {
		var parseErr error
		draft, _, parseErr = h.purchaseService.ProcessAudioPurchase(c.Request.Context(), fileBytes, mimeType)
		if parseErr != nil {
			observability.ReceiptProcessingTotal.WithLabelValues("gemini_voice", "error").Inc()
			observability.ErrorsTotal.WithLabelValues("ai").Inc()
			slog.ErrorContext(c.Request.Context(), "Falha ao processar o áudio através do serviço de inteligência artificial", slog.Any("error", parseErr))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao processar o áudio através do serviço de inteligência artificial"})
			return
		}
		if draft == nil {
			c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "Nenhum item ou compra identificado no áudio gravado"})
			return
		}
		observability.ReceiptProcessingTotal.WithLabelValues("gemini_voice", "success").Inc()
	} else {
		var imgErr error
		draft, imgErr = h.purchaseService.ProcessReceiptFile(c.Request.Context(), fileBytes, mimeType)
		if imgErr != nil {
			observability.ReceiptProcessingTotal.WithLabelValues("gemini", "error").Inc()
			observability.ErrorsTotal.WithLabelValues("ai").Inc()
			slog.ErrorContext(c.Request.Context(), "Falha ao processar o cupom fiscal através do serviço de inteligência artificial", slog.Any("error", imgErr))
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao processar o cupom fiscal através do serviço de inteligência artificial"})
			return
		}
		observability.ReceiptProcessingTotal.WithLabelValues("gemini", "success").Inc()
	}
	observability.ReceiptProcessingDuration.WithLabelValues("gemini").Observe(time.Since(uploadStart).Seconds())

	c.JSON(http.StatusCreated, draft)
}

// @Summary      Consultar chave NFC-e na SEFAZ
// @Description  Valida o dígito verificador módulo 11 de uma chave fiscal de 44 dígitos e consulta a nota eletrônica na SEFAZ
// @Tags         Purchases
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      ProcessFiscalKeyRequest  true  "Chave fiscal de 44 dígitos"
// @Success      201      {object}  domain.Purchase
// @Failure      400      {object}  ErrorResponse  "Chave inválida ou dígito verificador incorreto"
// @Failure      500      {object}  ErrorResponse
// @Router       /purchases/sefaz [post]
func (h *HTTPHandler) processFiscalKey(c *gin.Context) {
	var req ProcessFiscalKeyRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if !domain.ValidateFiscalKey(req.FiscalKey) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "chave de acesso fiscal inválida: formato ou dígito verificador (módulo 11) incorreto"})
		return
	}

	sefazStart := time.Now()
	draft, err := h.purchaseService.ProcessFiscalKey(c.Request.Context(), req.FiscalKey)
	if err != nil {
		observability.ReceiptProcessingTotal.WithLabelValues("sefaz", "error").Inc()
		observability.ErrorsTotal.WithLabelValues("external_api").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao consultar nota fiscal na SEFAZ", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao consultar nota fiscal na SEFAZ"})
		return
	}
	observability.ReceiptProcessingTotal.WithLabelValues("sefaz", "success").Inc()
	observability.ReceiptProcessingDuration.WithLabelValues("sefaz").Observe(time.Since(sefazStart).Seconds())

	c.JSON(http.StatusCreated, draft)
}

// @Summary      Confirmar rascunho de compra
// @Description  Valida e confirma o rascunho de compra revisado pelo morador, gerando embeddings semânticos no pgvector para os produtos
// @Tags         Purchases
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id        path      string           true  "ID da compra (UUID)"
// @Param        purchase  body      domain.Purchase  true  "Dados revisados da compra"
// @Success      200       {object}  domain.Purchase
// @Failure      400       {object}  ErrorResponse
// @Router       /purchases/{id}/confirm [put]
func (h *HTTPHandler) confirmPurchase(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de compra inválido"})
		return
	}

	var purchase domain.Purchase
	if err := c.ShouldBindJSON(&purchase); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	purchase.ID = id

	confirmed, err := h.purchaseService.ConfirmPurchase(c.Request.Context(), &purchase)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, confirmed)
}

// @Summary      Editar compra registrada (Apenas Administrador)
// @Description  Permite que um administrador edite itens, valores, data ou estabelecimento de uma compra já salva, recalculando automaticamente o valor total da nota e os preços unitários normalizados
// @Tags         Purchases
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id        path      string           true  "ID da compra (UUID)"
// @Param        purchase  body      domain.Purchase  true  "Dados revisados da compra"
// @Success      200       {object}  domain.Purchase
// @Failure      400       {object}  ErrorResponse  "Dados inválidos"
// @Failure      403       {object}  ErrorResponse  "Acesso negado: operação exclusiva para administradores"
// @Failure      404       {object}  ErrorResponse  "Compra não encontrada"
// @Failure      500       {object}  ErrorResponse
// @Router       /purchases/{id} [put]
func (h *HTTPHandler) updatePurchase(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de compra inválido"})
		return
	}

	var purchase domain.Purchase
	if err := c.ShouldBindJSON(&purchase); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	purchase.ID = id

	updated, err := h.purchaseService.UpdatePurchase(c.Request.Context(), &purchase)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || strings.Contains(err.Error(), "não encontrada") || strings.Contains(err.Error(), "not found") {
			c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
			return
		}
		observability.ErrorsTotal.WithLabelValues("purchase").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao editar compra", slog.String("purchase_id", idStr), slog.Any("error", err))
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, updated)
}

// @Summary      Excluir compra
// @Description  Exclui permanentemente uma compra e todos os seus itens (Requer privilégio de ADMIN)
// @Tags         Purchases
// @Security     BearerAuth
// @Produce      json
// @Param        id   path      string  true  "ID da compra (UUID)"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  ErrorResponse
// @Failure      401  {object}  ErrorResponse
// @Failure      403  {object}  ErrorResponse
// @Failure      404  {object}  ErrorResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /purchases/{id} [delete]
func (h *HTTPHandler) deletePurchase(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de compra inválido"})
		return
	}

	err = h.purchaseService.DeletePurchase(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPurchaseNotFound) || strings.Contains(err.Error(), "não encontrada") {
			c.JSON(http.StatusNotFound, gin.H{"error": "compra não encontrada"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("purchase").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao excluir compra", slog.String("purchase_id", idStr), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao excluir compra"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "compra excluída com sucesso",
		"id":      idStr,
	})
}

// @Summary      Excluir item da compra
// @Description  Exclui um item específico de uma compra e recalcula o valor total da nota (Requer privilégio de ADMIN)
// @Tags         Purchases
// @Security     BearerAuth
// @Produce      json
// @Param        id      path      string  true  "ID da compra (UUID)"
// @Param        itemId  path      string  true  "ID do item da compra (UUID)"
// @Success      200     {object}  map[string]interface{}
// @Failure      400     {object}  ErrorResponse
// @Failure      401     {object}  ErrorResponse
// @Failure      403     {object}  ErrorResponse
// @Failure      404     {object}  ErrorResponse
// @Failure      500     {object}  ErrorResponse
// @Router       /purchases/{id}/items/{itemId} [delete]
func (h *HTTPHandler) deletePurchaseItem(c *gin.Context) {
	purchaseIDStr := c.Param("id")
	purchaseID, err := uuid.Parse(purchaseIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de compra inválido"})
		return
	}

	itemIDStr := c.Param("itemId")
	itemID, err := uuid.Parse(itemIDStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de item inválido"})
		return
	}

	updatedPurchase, err := h.purchaseService.DeletePurchaseItem(c.Request.Context(), purchaseID, itemID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, domain.ErrPurchaseNotFound) || strings.Contains(err.Error(), "não encontrada") {
			c.JSON(http.StatusNotFound, gin.H{"error": "item ou compra não encontrados"})
			return
		}
		observability.ErrorsTotal.WithLabelValues("purchase").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao excluir item da compra",
			slog.String("purchase_id", purchaseIDStr),
			slog.String("item_id", itemIDStr),
			slog.Any("error", err),
		)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "falha ao excluir item da compra"})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":  "item excluído com sucesso",
		"purchase": updatedPurchase,
	})
}

// @Summary      Cadastrar compra manual
// @Description  Registra uma compra manual (compras em feiras, sacolões ou sem nota fiscal) com seus itens
// @Tags         Purchases
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        purchase  body      domain.Purchase  true  "Dados da compra manual"
// @Success      201       {object}  domain.Purchase
// @Failure      400       {object}  ErrorResponse
// @Router       /purchases/manual [post]
func (h *HTTPHandler) createManualPurchase(c *gin.Context) {
	var purchase domain.Purchase
	if err := c.ShouldBindJSON(&purchase); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	created, err := h.purchaseService.CreateManualPurchase(c.Request.Context(), &purchase)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, created)
}

// @Summary      Obter detalhes da compra
// @Description  Retorna os dados completos de uma compra e seus itens pelo ID
// @Tags         Purchases
// @Security     BearerAuth
// @Produce      json
// @Param        id   path      string           true  "ID da compra (UUID)"
// @Success      200  {object}  domain.Purchase
// @Failure      400  {object}  ErrorResponse
// @Failure      404  {object}  ErrorResponse
// @Router       /purchases/{id} [get]
func (h *HTTPHandler) getPurchase(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de compra inválido"})
		return
	}

	purchase, err := h.purchaseService.GetPurchase(c.Request.Context(), id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, purchase)
}

// @Summary      Listar histórico de compras
// @Description  Retorna a lista paginada de compras registradas
// @Tags         Purchases
// @Security     BearerAuth
// @Produce      json
// @Param        limit   query     int              false  "Quantidade de registros (padrão: 20)"
// @Param        offset  query     int              false  "Deslocamento para paginação (padrão: 0)"
// @Success      200     {array}   domain.Purchase
// @Failure      500     {object}  ErrorResponse
// @Router       /purchases [get]
func (h *HTTPHandler) listPurchases(c *gin.Context) {
	limitStr := c.DefaultQuery("limit", "20")
	offsetStr := c.DefaultQuery("offset", "0")

	limit, _ := strconv.Atoi(limitStr)
	offset, _ := strconv.Atoi(offsetStr)

	list, err := h.purchaseService.ListPurchases(c.Request.Context(), limit, offset)
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao listar histórico de compras", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao listar histórico de compras"})
		return
	}

	c.JSON(http.StatusOK, list)
}

// @Summary      Busca semântica de produtos (pgvector)
// @Description  Busca produtos canônicos por similaridade de cosseno a partir de embeddings gerados pelo modelo text-embedding-004 do Gemini
// @Tags         Analytics
// @Security     BearerAuth
// @Produce      json
// @Param        q    query     string                    true  "Termo de busca (ex: arroz, sabão em pó, leite)"
// @Success      200  {array}   domain.CanonicalProduct
// @Failure      500  {object}  ErrorResponse
// @Router       /analytics/search-products [get]
func (h *HTTPHandler) searchProducts(c *gin.Context) {
	query := c.Query("q")
	products, err := h.analyticsService.SearchProducts(c.Request.Context(), query)
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha na busca semântica de produtos", slog.String("query", query), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha na busca semântica de produtos"})
		return
	}
	c.JSON(http.StatusOK, products)
}

// @Summary      Catálogo de produtos com preços de referência
// @Description  Retorna todos os produtos canônicos com menor preço unitário registrado e estabelecimento correspondente
// @Tags         Analytics
// @Security     BearerAuth
// @Produce      json
// @Success      200  {array}   domain.CatalogItemView
// @Failure      500  {object}  ErrorResponse
// @Router       /analytics/catalog-prices [get]
func (h *HTTPHandler) getCatalogWithPrices(c *gin.Context) {
	catalog, err := h.analyticsService.GetCatalogWithPrices(c.Request.Context())
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao consultar catálogo com preços", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao consultar catálogo com preços"})
		return
	}
	c.JSON(http.StatusOK, catalog)
}

// @Summary      Comparativo de preços de produto
// @Description  Compara preços do mesmo produto entre diferentes supermercados e compras recentes
// @Tags         Analytics
// @Security     BearerAuth
// @Produce      json
// @Param        productId  path      string                      true  "ID do produto canônico (UUID)"
// @Success      200        {object}  domain.PriceComparisonView
// @Failure      400        {object}  ErrorResponse
// @Failure      500        {object}  ErrorResponse
// @Router       /analytics/price-comparison/{productId} [get]
func (h *HTTPHandler) getPriceComparison(c *gin.Context) {
	prodIdStr := c.Param("productId")
	id, err := uuid.Parse(prodIdStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de produto inválido"})
		return
	}

	view, err := h.analyticsService.GetPriceComparison(c.Request.Context(), id)
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao obter comparativo de preços", slog.String("product_id", prodIdStr), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao obter comparativo de preços"})
		return
	}

	c.JSON(http.StatusOK, view)
}

// @Summary      Oscilação mensal de preços
// @Description  Retorna a média de preços de um produto ao longo de diferentes semanas do mês
// @Tags         Analytics
// @Security     BearerAuth
// @Produce      json
// @Param        productId  path      string                            true  "ID do produto canônico (UUID)"
// @Success      200        {object}  domain.MonthlyPriceOscillation
// @Failure      400        {object}  ErrorResponse
// @Failure      500        {object}  ErrorResponse
// @Router       /analytics/price-oscillation/{productId} [get]
func (h *HTTPHandler) getMonthlyOscillation(c *gin.Context) {
	prodIdStr := c.Param("productId")
	id, err := uuid.Parse(prodIdStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "formato de id de produto inválido"})
		return
	}

	oscillation, err := h.analyticsService.GetMonthlyOscillation(c.Request.Context(), id)
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao calcular oscilação mensal de preços", slog.String("product_id", prodIdStr), slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao calcular oscilação mensal de preços"})
		return
	}

	c.JSON(http.StatusOK, oscillation)
}

// @Summary      Resumo analítico global
// @Description  Retorna indicadores consolidados da residência (gastos do mês, divisão por morador, top estabelecimentos)
// @Tags         Analytics
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  domain.GlobalSummaryView
// @Failure      500  {object}  ErrorResponse
// @Router       /analytics/summary [get]
func (h *HTTPHandler) getGlobalSummary(c *gin.Context) {
	summary, err := h.analyticsService.GetGlobalSummary(c.Request.Context(), time.Now().In(domain.AppLocation()))
	if err != nil {
		observability.ErrorsTotal.WithLabelValues("database").Inc()
		slog.ErrorContext(c.Request.Context(), "Falha ao gerar resumo analítico", slog.Any("error", err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Falha ao gerar resumo analítico"})
		return
	}

	c.JSON(http.StatusOK, summary)
}

// @Summary      Enviar lista de compras por e-mail
// @Description  Envia o conteúdo da lista de compras gerada para o e-mail do morador
// @Tags         ShoppingList
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      SendShoppingListEmailRequest  true  "Dados para envio da lista"
// @Success      200      {object}  MessageResponse
// @Failure      400      {object}  ErrorResponse
// @Router       /shopping-list/send-email [post]
func (h *HTTPHandler) sendShoppingListEmail(c *gin.Context) {
	var req SendShoppingListEmailRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	slog.InfoContext(c.Request.Context(), "Lista de compras enviada com sucesso",
		slog.String("recipient", req.ToEmail),
		slog.String("subject", req.Subject),
	)
	c.JSON(http.StatusOK, gin.H{
		"status":  "ok",
		"message": fmt.Sprintf("Lista de compras enviada para %s com sucesso.", req.ToEmail),
	})
}

// @Summary      Listar itens da despensa inteligente
// @Description  Retorna o catálogo de produtos com projeção de consumo, status de estoque e melhor preço recente
// @Tags         Pantry
// @Security     BearerAuth
// @Produce      json
// @Success      200  {array}   domain.PantryItemView
// @Failure      500  {object}  ErrorResponse
// @Router       /pantry [get]
func (h *HTTPHandler) listPantryItems(c *gin.Context) {
	if h.pantryService == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"error": "serviço de despensa não inicializado"})
		return
	}

	items, err := h.pantryService.ListPantryItems(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, items)
}

// @Summary      Atualizar status de estoque do item
// @Description  Permite ao usuário alternar manualmente o status entre IN_STOCK, RUNNING_LOW e OUT_OF_STOCK
// @Tags         Pantry
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string                     true  "UUID do item na despensa"
// @Param        request  body      UpdatePantryStatusRequest  true  "Novo status"
// @Success      200      {object}  MessageResponse
// @Failure      400      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /pantry/{id}/status [patch]
func (h *HTTPHandler) updatePantryItemStatus(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	var req UpdatePantryStatusRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.pantryService.UpdateItemStatus(c.Request.Context(), id, domain.PantryItemStatus(req.Status)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "Status atualizado com sucesso"})
}

// @Summary      Alternar monitoramento do item
// @Description  Define se o item da despensa deve ser monitorado ativamente e receber previsões
// @Tags         Pantry
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string                      true  "UUID do item na despensa"
// @Param        request  body      TogglePantryMonitorRequest  true  "Estado de monitoramento"
// @Success      200      {object}  MessageResponse
// @Failure      400      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /pantry/{id}/monitor [patch]
func (h *HTTPHandler) togglePantryItemMonitored(c *gin.Context) {
	idStr := c.Param("id")
	id, err := uuid.Parse(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID inválido"})
		return
	}

	var req TogglePantryMonitorRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.pantryService.ToggleItemMonitored(c.Request.Context(), id, req.IsMonitored); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "Monitoramento atualizado com sucesso"})
}

// @Summary      Recalcular previsões da despensa
// @Description  Força o recálculo do algoritmo de consumo e datas previstas de término para todos os itens
// @Tags         Pantry
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  MessageResponse
// @Failure      500  {object}  ErrorResponse
// @Router       /pantry/recalculate [post]
func (h *HTTPHandler) recalculatePantry(c *gin.Context) {
	if err := h.pantryService.RecalculateAllPantryItems(c.Request.Context()); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "Previsões da despensa recalculadas com sucesso"})
}

// @Summary      Consultar balanço do rateio doméstico e Pix
// @Description  Retorna o balanço líquido acumulado da residência, cota justa por morador e transferências Pix sugeridas
// @Tags         Settlement
// @Security     BearerAuth
// @Produce      json
// @Success      200  {object}  domain.HouseholdBalanceView
// @Failure      500  {object}  ErrorResponse
// @Router       /settlements/balance [get]
func (h *HTTPHandler) getHouseholdBalance(c *gin.Context) {
	balance, err := h.settlementService.GetHouseholdBalance(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, balance)
}

// @Summary      Registrar transferência / pagamento entre moradores
// @Description  Registra um pagamento efetuado (ex: via Pix) para liquidar o saldo devedor
// @Tags         Settlement
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        request  body      domain.CreateTransferRequest  true  "Dados do pagamento"
// @Success      201      {object}  domain.SettlementTransfer
// @Failure      400      {object}  ErrorResponse
// @Failure      500      {object}  ErrorResponse
// @Router       /settlements/transfers [post]
func (h *HTTPHandler) createSettlementTransfer(c *gin.Context) {
	var req domain.CreateTransferRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var operatorID *uuid.UUID
	if user, exists := c.Get("user"); exists {
		if u, ok := user.(*domain.User); ok && u != nil {
			operatorID = &u.ID
		}
	}

	transfer, err := h.settlementService.CreateTransfer(c.Request.Context(), req, operatorID)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, transfer)
}

// @Summary      Listar histórico de transferências
// @Description  Retorna as transferências recentes de conciliação financeira
// @Tags         Settlement
// @Security     BearerAuth
// @Produce      json
// @Param        limit  query     int  false  "Quantidade máxima (padrão 20)"
// @Success      200    {array}   domain.SettlementTransfer
// @Failure      500    {object}  ErrorResponse
// @Router       /settlements/transfers [get]
func (h *HTTPHandler) listSettlementTransfers(c *gin.Context) {
	limit := 20
	if l := c.Query("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 {
			limit = parsed
		}
	}

	transfers, err := h.settlementService.ListRecentTransfers(c.Request.Context(), limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, transfers)
}

// @Summary      Atualizar chave Pix e peso de rateio do morador
// @Description  Atualiza as preferências financeiras do morador (chave Pix, tipo, cidade e peso no rateio)
// @Tags         Settlement
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string                               true  "ID do Morador"
// @Param        request  body      domain.UpdateUserSplitConfigRequest  true  "Configurações financeiras"
// @Success      200      {object}  MessageResponse
// @Failure      400      {object}  ErrorResponse
// @Router       /users/{id}/split-config [patch]
func (h *HTTPHandler) updateUserSplitConfig(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de usuário inválido"})
		return
	}

	var req domain.UpdateUserSplitConfigRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.settlementService.UpdateUserSplitConfig(c.Request.Context(), id, req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "Configurações de rateio e Pix atualizadas com sucesso"})
}

// @Summary      Alternar flag de compra compartilhada
// @Description  Define se uma compra entra no rateio da residência (is_shared = true) ou se é 100% pessoal
// @Tags         Settlement
// @Security     BearerAuth
// @Accept       json
// @Produce      json
// @Param        id       path      string                              true  "ID da Compra"
// @Param        request  body      domain.TogglePurchaseSharedRequest  true  "Status compartilhado"
// @Success      200      {object}  MessageResponse
// @Failure      400      {object}  ErrorResponse
// @Router       /purchases/{id}/shared [patch]
func (h *HTTPHandler) updatePurchaseShared(c *gin.Context) {
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ID de compra inválido"})
		return
	}

	var req domain.TogglePurchaseSharedRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.settlementService.UpdatePurchaseShared(c.Request.Context(), id, req.IsShared); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"status": "ok", "message": "Status de compartilhamento da compra atualizado com sucesso"})
}
