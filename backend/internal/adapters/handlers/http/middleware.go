package http

import (
	"fmt"
	"maps"
	"net/http"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"golang.org/x/time/rate"
)

const CurrentUserContextKey = "current_user"

// AuthMiddleware valida o token JWT contido no header Authorization: Bearer <token>.
// OTIMIZAÇÃO: Utiliza strings.Cut em vez de strings.SplitN para eliminar alocação de slice no heap
// a cada requisição autenticada.
func AuthMiddleware(authService ports.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		authHeader := c.GetHeader("Authorization")
		if authHeader == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Acesso não autorizado: token de autenticação não informado",
			})
			return
		}

		prefix, tokenStr, found := strings.Cut(authHeader, " ")
		if !found || !strings.EqualFold(prefix, "Bearer") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Formato de autorização inválido. Utilize 'Bearer <token>'",
			})
			return
		}

		tokenStr = strings.TrimSpace(tokenStr)
		user, err := authService.ValidateToken(c.Request.Context(), tokenStr)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": err.Error(),
			})
			return
		}

		c.Set(CurrentUserContextKey, user)
		c.Next()
	}
}

// RequireAdminMiddleware assegura que apenas usuários com papel de ADMIN possam prosseguir
func RequireAdminMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		user := GetCurrentUser(c)
		if user == nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"error": "Acesso não autorizado: usuário não identificado",
			})
			return
		}

		if user.Role != domain.UserRoleAdmin {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{
				"error": "Acesso negado: operação exclusiva para administradores da residência",
			})
			return
		}

		c.Next()
	}
}

// GetCurrentUser recupera o usuário autenticado do contexto do Gin
func GetCurrentUser(c *gin.Context) *domain.User {
	val, exists := c.Get(CurrentUserContextKey)
	if !exists {
		return nil
	}
	user, ok := val.(*domain.User)
	if !ok {
		return nil
	}
	return user
}

// canActOn diz se o usuário logado pode agir sobre o morador id: o admin sobre todos, o morador só sobre si mesmo.
func canActOn(c *gin.Context, id uuid.UUID) bool {
	user := GetCurrentUser(c)
	return user != nil && (user.Role == domain.UserRoleAdmin || user.ID == id)
}

// SecurityHeadersMiddleware adiciona headers de proteção contra clickjacking, MIME sniffing e XSS
func SecurityHeadersMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("X-Content-Type-Options", "nosniff")
		c.Writer.Header().Set("X-Frame-Options", "DENY")
		c.Writer.Header().Set("X-XSS-Protection", "1; mode=block")
		c.Writer.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Writer.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		c.Writer.Header().Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob: *; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'")

		// Se estiver em conexão TLS/HTTPS
		if c.Request.TLS != nil || strings.EqualFold(c.GetHeader("X-Forwarded-Proto"), "https") {
			c.Writer.Header().Set("Strict-Transport-Security", "max-age=31536000; includeSubDomains")
		}

		c.Next()
	}
}

// CORSMiddleware implementa política de CORS estrita.
// OTIMIZAÇÃO: As origens permitidas são indexadas em map[string]struct{} na inicialização,
// transformando a verificação de O(N) para O(1) sem alocações em tempo de requisição.
func CORSMiddleware() gin.HandlerFunc {
	allowedOriginsEnv := os.Getenv("CORS_ALLOWED_ORIGINS")
	var allowedOrigins []string
	if allowedOriginsEnv != "" {
		for o := range strings.SplitSeq(allowedOriginsEnv, ",") {
			if trimmed := strings.TrimSpace(o); trimmed != "" {
				allowedOrigins = append(allowedOrigins, trimmed)
			}
		}
	}
	if len(allowedOrigins) == 0 {
		// Origens de desenvolvimento locais padrão
		allowedOrigins = []string{
			"http://localhost:5173",
			"http://127.0.0.1:5173",
			"http://localhost:3000",
			"http://localhost:8080",
		}
	}

	originsMap := make(map[string]struct{}, len(allowedOrigins))
	allowAll := false
	for _, o := range allowedOrigins {
		if o == "*" {
			allowAll = true
		}
		originsMap[strings.ToLower(o)] = struct{}{}
	}

	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if allowAll {
				// Wildcard nunca pode ecoar Origin junto com Access-Control-Allow-Credentials: true
				c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
				c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
				c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")
				c.Writer.Header().Set("Access-Control-Max-Age", "86400")
			} else if _, isAllowed := originsMap[strings.ToLower(origin)]; isAllowed {
				c.Writer.Header().Set("Access-Control-Allow-Origin", origin)
				c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
				c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
				c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE, PATCH")
				c.Writer.Header().Set("Access-Control-Max-Age", "86400")
			}
		}

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// --- Rate Limiting In-Memory Otimizado com golang.org/x/time/rate ---

type clientLimiter struct {
	limiter  *rate.Limiter
	lastSeen atomic.Int64 // timestamp UnixNano para atualização sem lock exclusivo
}

type IPRateLimiter struct {
	mu      sync.RWMutex
	clients map[string]*clientLimiter
	r       rate.Limit
	b       int
	stopCh  chan struct{}
}

// NewIPRateLimiter cria um limitador por IP com RWMutex de baixa contenção e
// rotina de compactação de map que evita vazamento de buckets ("map never shrinks").
// r: taxa de requisições por segundo permitidas
// b: burst (capacidade máxima do bucket)
func NewIPRateLimiter(r rate.Limit, b int) *IPRateLimiter {
	limiter := &IPRateLimiter{
		clients: make(map[string]*clientLimiter),
		r:       r,
		b:       b,
		stopCh:  make(chan struct{}),
	}

	// Limpeza e compactação periódica a cada 5 minutos usando maps.DeleteFunc (Go 1.21+)
	go func() {
		ticker := time.NewTicker(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-limiter.stopCh:
				return
			case <-ticker.C:
				limiter.mu.Lock()
				tenMinutesAgo := time.Now().UnixNano() - int64(10*time.Minute)
				maps.DeleteFunc(limiter.clients, func(ip string, client *clientLimiter) bool {
					return client.lastSeen.Load() <= tenMinutesAgo
				})
				limiter.mu.Unlock()
			}
		}
	}()

	return limiter
}

// Close finaliza a goroutine de limpeza do rate limiter
func (i *IPRateLimiter) Close() {
	select {
	case <-i.stopCh:
	default:
		close(i.stopCh)
	}
}

// getLimiter recupera ou instancia um limitador para o IP informado.
// OTIMIZAÇÃO: RLock concorrente no fast-path e lastSeen atualizado via atomic.Int64.
func (i *IPRateLimiter) getLimiter(ip string) *rate.Limiter {
	now := time.Now().UnixNano()

	// Fast path: RLock concorrente sem contenção entre clientes já registrados
	i.mu.RLock()
	client, exists := i.clients[ip]
	i.mu.RUnlock()

	if exists {
		client.lastSeen.Store(now)
		return client.limiter
	}

	// Slow path: Lock exclusivo apenas para novos IPs
	i.mu.Lock()
	defer i.mu.Unlock()

	if client, exists = i.clients[ip]; exists {
		client.lastSeen.Store(now)
		return client.limiter
	}

	l := rate.NewLimiter(i.r, i.b)
	c := &clientLimiter{limiter: l}
	c.lastSeen.Store(now)
	i.clients[ip] = c
	return l
}

// RateLimitMiddleware cria middleware para limitar requisições de acordo com a taxa informada
func RateLimitMiddleware(limiter *IPRateLimiter, actionName string) gin.HandlerFunc {
	return func(c *gin.Context) {
		ip := c.ClientIP()
		l := limiter.getLimiter(ip)
		if !l.Allow() {
			c.Header("Retry-After", "60")
			c.AbortWithStatusJSON(http.StatusTooManyRequests, gin.H{
				"error": fmt.Sprintf("Muitas requisições para '%s'. Por favor, aguarde alguns instantes antes de tentar novamente.", actionName),
			})
			return
		}
		c.Next()
	}
}
