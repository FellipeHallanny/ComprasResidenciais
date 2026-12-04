package services_test

import (
	"context"
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/services"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// Após bloquear um morador, InvalidateUser precisa derrubar o acesso já no próximo request,
// em vez de esperar o cache de 60s expirar.
func TestAuthService_InvalidateUserAppliesBlockImmediately(t *testing.T) {
	const secret = "segredo-de-teste-com-pelo-menos-32-caracteres"
	userID := uuid.New()
	repo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	svc := services.NewAuthService(repo, secret)

	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, services.AuthClaims{
		UserID:           userID,
		RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
	}).SignedString([]byte(secret))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	if _, err := svc.ValidateToken(ctx, token); err != nil {
		t.Fatalf("token válido rejeitado: %v", err)
	}

	// Admin bloqueia o morador: o banco passa a ter um registro novo com is_blocked = true
	repo.user = &domain.User{ID: userID, Name: "Morador", IsBlocked: true}
	if _, err := svc.ValidateToken(ctx, token); err != nil {
		t.Fatalf("sem invalidar, o cache ainda deveria aceitar (pré-condição do teste): %v", err)
	}

	svc.InvalidateUser(userID)
	if _, err := svc.ValidateToken(ctx, token); err == nil {
		t.Fatal("morador bloqueado continuou com acesso após InvalidateUser")
	}
}
