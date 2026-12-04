package http

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"ComprasResidenciais/internal/core/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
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
