package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// withCaller simula o AuthMiddleware colocando o usuário logado no contexto.
func withCaller(u *domain.User) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set(CurrentUserContextKey, u)
		c.Next()
	}
}

// Um MEMBER não pode agir sobre dados de outro morador. Os serviços ficam nil:
// se a checagem falhar, o handler entra no serviço e o teste quebra.
func TestMemberCannotActOnOtherUsers(t *testing.T) {
	gin.SetMode(gin.TestMode)
	member := &domain.User{ID: uuid.New(), Role: domain.UserRoleMember}
	other := uuid.New().String()

	h := &HTTPHandler{}
	r := gin.New()
	r.Use(withCaller(member))
	r.PUT("/users/:id", h.updateUser)
	r.POST("/users/:id/telegram-token", h.generateTelegramToken)
	r.DELETE("/users/:id/telegram", h.unlinkTelegram)
	r.PATCH("/users/:id/split-config", h.updateUserSplitConfig)
	r.POST("/settlements/transfers", h.createSettlementTransfer)

	cases := []struct {
		name, method, path string
		body               any
	}{
		{"trocar senha de outro", http.MethodPut, "/users/" + other, map[string]any{"name": "x", "new_password": "hack"}},
		{"promover a si mesmo a admin", http.MethodPut, "/users/" + member.ID.String(), map[string]any{"name": "x", "role": domain.UserRoleAdmin}},
		{"bloquear a si mesmo", http.MethodPut, "/users/" + member.ID.String(), map[string]any{"name": "x", "is_blocked": true}},
		{"gerar código Telegram de outro", http.MethodPost, "/users/" + other + "/telegram-token", nil},
		{"desvincular Telegram de outro", http.MethodDelete, "/users/" + other + "/telegram", nil},
		{"trocar chave Pix de outro", http.MethodPatch, "/users/" + other + "/split-config", map[string]any{"pix_key": "minha"}},
		{"transferência entre terceiros", http.MethodPost, "/settlements/transfers", domain.CreateTransferRequest{FromUserID: uuid.New(), ToUserID: uuid.New(), Amount: 500}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(tc.body)
			req, _ := http.NewRequest(tc.method, tc.path, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("esperado 403, obtido %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

type stubAuthService struct {
	ports.AuthService
	user *domain.User
}

func (s *stubAuthService) ValidateToken(ctx context.Context, token string) (*domain.User, error) {
	return s.user, nil
}

type stubPurchaseService struct {
	ports.PurchaseService
	byID               map[uuid.UUID]*domain.Purchase
	processFiscalFn    func(ctx context.Context, key string) (*domain.Purchase, error)
}

func (s *stubPurchaseService) GetPurchase(ctx context.Context, id uuid.UUID) (*domain.Purchase, error) {
	if p, ok := s.byID[id]; ok {
		return p, nil
	}
	return nil, domain.ErrPurchaseNotFound
}

func (s *stubPurchaseService) ProcessFiscalKey(ctx context.Context, key string) (*domain.Purchase, error) {
	if s.processFiscalFn != nil {
		return s.processFiscalFn(ctx, key)
	}
	return nil, domain.ErrSefazNotImplemented
}

func TestMemberCannotCallAdminRoutes(t *testing.T) {
	gin.SetMode(gin.TestMode)
	member := &domain.User{ID: uuid.New(), Role: domain.UserRoleMember}

	h := &HTTPHandler{
		authService: &stubAuthService{user: member},
	}
	r := gin.New()
	h.RegisterRoutes(r)
	t.Cleanup(h.Close)

	storeID := uuid.New().String()
	cases := []struct {
		name, method, path string
		body               any
	}{
		{"criar morador", http.MethodPost, "/api/v1/users", map[string]any{"name": "Extra", "email": "e@e.com"}},
		{"editar estabelecimento", http.MethodPut, "/api/v1/stores/" + storeID, map[string]any{"name": "Fake"}},
		{"excluir estabelecimento", http.MethodDelete, "/api/v1/stores/" + storeID, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body, _ := json.Marshal(tc.body)
			req, _ := http.NewRequest(tc.method, tc.path, bytes.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer valid-token")
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			if w.Code != http.StatusForbidden {
				t.Fatalf("esperado 403, obtido %d: %s", w.Code, w.Body.String())
			}
		})
	}
}

func TestUpdatePurchaseSharedAuthz(t *testing.T) {
	gin.SetMode(gin.TestMode)
	member := &domain.User{ID: uuid.New(), Role: domain.UserRoleMember}
	otherUser := uuid.New()
	ownPurchaseID := uuid.New()
	otherPurchaseID := uuid.New()

	var sharedUpdated []uuid.UUID
	h := &HTTPHandler{
		purchaseService: &stubPurchaseService{
			byID: map[uuid.UUID]*domain.Purchase{
				ownPurchaseID:   {ID: ownPurchaseID, UserID: member.ID},
				otherPurchaseID: {ID: otherPurchaseID, UserID: otherUser},
			},
		},
		settlementService: &mockSettlementService{
			updateSharedFunc: func(ctx context.Context, purchaseID uuid.UUID, isShared bool) error {
				sharedUpdated = append(sharedUpdated, purchaseID)
				return nil
			},
		},
	}

	r := gin.New()
	r.Use(withCaller(member))
	r.PATCH("/purchases/:id/shared", h.updatePurchaseShared)

	t.Run("member não pode alterar compra de outro", func(t *testing.T) {
		body, _ := json.Marshal(domain.TogglePurchaseSharedRequest{IsShared: false})
		req, _ := http.NewRequest(http.MethodPatch, "/purchases/"+otherPurchaseID.String()+"/shared", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusForbidden {
			t.Fatalf("esperado 403, obtido %d: %s", w.Code, w.Body.String())
		}
		if len(sharedUpdated) != 0 {
			t.Fatalf("settlementService não deveria ter sido chamado")
		}
	})

	t.Run("member recebe 404 para compra inexistente", func(t *testing.T) {
		body, _ := json.Marshal(domain.TogglePurchaseSharedRequest{IsShared: false})
		req, _ := http.NewRequest(http.MethodPatch, "/purchases/"+uuid.New().String()+"/shared", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("esperado 404, obtido %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("member pode alterar a própria compra", func(t *testing.T) {
		body, _ := json.Marshal(domain.TogglePurchaseSharedRequest{IsShared: false})
		req, _ := http.NewRequest(http.MethodPatch, "/purchases/"+ownPurchaseID.String()+"/shared", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusOK {
			t.Fatalf("esperado 200, obtido %d: %s", w.Code, w.Body.String())
		}
		if len(sharedUpdated) != 1 || sharedUpdated[0] != ownPurchaseID {
			t.Fatalf("esperado chamada para %s, obtido %v", ownPurchaseID, sharedUpdated)
		}
	})
}

func TestCORSMiddleware_WildcardDoesNotSendCredentials(t *testing.T) {
	gin.SetMode(gin.TestMode)
	t.Setenv("CORS_ALLOWED_ORIGINS", "*")

	r := gin.New()
	r.Use(CORSMiddleware())
	r.GET("/ping", func(c *gin.Context) { c.Status(http.StatusOK) })

	req, _ := http.NewRequest(http.MethodGet, "/ping", nil)
	req.Header.Set("Origin", "https://evil.example")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if got := w.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("esperado Access-Control-Allow-Origin=*, obtido %q", got)
	}
	if got := w.Header().Get("Access-Control-Allow-Credentials"); got != "" {
		t.Fatalf("wildcard CORS não pode enviar Access-Control-Allow-Credentials, obtido %q", got)
	}
}

func TestSettlementUpdates_Return404WhenNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	admin := &domain.User{ID: uuid.New(), Role: domain.UserRoleAdmin}

	h := &HTTPHandler{
		settlementService: &mockSettlementService{
			updateSplitFunc: func(ctx context.Context, userID uuid.UUID, req domain.UpdateUserSplitConfigRequest) error {
				return pgx.ErrNoRows
			},
			updateSharedFunc: func(ctx context.Context, purchaseID uuid.UUID, isShared bool) error {
				return pgx.ErrNoRows
			},
		},
	}
	r := gin.New()
	r.Use(withCaller(admin))
	r.PATCH("/users/:id/split-config", h.updateUserSplitConfig)
	r.PATCH("/purchases/:id/shared", h.updatePurchaseShared)

	t.Run("split-config inexistente retorna 404", func(t *testing.T) {
		body, _ := json.Marshal(domain.UpdateUserSplitConfigRequest{SplitWeight: 1.0})
		req, _ := http.NewRequest(http.MethodPatch, "/users/"+uuid.New().String()+"/split-config", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("esperado 404, obtido %d: %s", w.Code, w.Body.String())
		}
	})

	t.Run("purchase shared inexistente retorna 404", func(t *testing.T) {
		body, _ := json.Marshal(domain.TogglePurchaseSharedRequest{IsShared: false})
		req, _ := http.NewRequest(http.MethodPatch, "/purchases/"+uuid.New().String()+"/shared", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Fatalf("esperado 404, obtido %d: %s", w.Code, w.Body.String())
		}
	})
}

func TestProcessFiscalKey_Returns501WhenSefazNotImplemented(t *testing.T) {
	gin.SetMode(gin.TestMode)
	h := &HTTPHandler{
		purchaseService: &stubPurchaseService{},
	}
	r := gin.New()
	r.POST("/purchases/sefaz", h.processFiscalKey)

	// Chave de 44 dígitos com DV módulo 11 válido
	validKey := "35260512345678000195650010000001231000000128"
	if !domain.ValidateFiscalKey(validKey) {
		// Calcula DV válido dinamicamente caso necessário
		base := "3526051234567800019565001000000123100000012"
		sum := 0
		weight := 2
		for i := len(base) - 1; i >= 0; i-- {
			sum += int(base[i]-'0') * weight
			weight++
			if weight > 9 {
				weight = 2
			}
		}
		rem := sum % 11
		dv := 0
		if rem >= 2 {
			dv = 11 - rem
		}
		validKey = base + string(rune('0'+dv))
	}

	body, _ := json.Marshal(ProcessFiscalKeyRequest{FiscalKey: validKey})
	req, _ := http.NewRequest(http.MethodPost, "/purchases/sefaz", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)

	if w.Code != http.StatusNotImplemented {
		t.Fatalf("esperado 501 Not Implemented, obtido %d: %s", w.Code, w.Body.String())
	}
}
