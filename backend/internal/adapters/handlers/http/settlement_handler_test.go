package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type mockSettlementService struct {
	balanceFunc      func(ctx context.Context) (*domain.HouseholdBalanceView, error)
	createFunc       func(ctx context.Context, req domain.CreateTransferRequest, operatorID *uuid.UUID) (*domain.SettlementTransfer, error)
	listFunc         func(ctx context.Context, limit int) ([]domain.SettlementTransfer, error)
	updateSplitFunc  func(ctx context.Context, userID uuid.UUID, req domain.UpdateUserSplitConfigRequest) error
	updateSharedFunc func(ctx context.Context, purchaseID uuid.UUID, isShared bool) error
}

func (m *mockSettlementService) GetHouseholdBalance(ctx context.Context) (*domain.HouseholdBalanceView, error) {
	if m.balanceFunc != nil {
		return m.balanceFunc(ctx)
	}
	return &domain.HouseholdBalanceView{}, nil
}

func (m *mockSettlementService) CreateTransfer(ctx context.Context, req domain.CreateTransferRequest, operatorID *uuid.UUID) (*domain.SettlementTransfer, error) {
	if m.createFunc != nil {
		return m.createFunc(ctx, req, operatorID)
	}
	return &domain.SettlementTransfer{}, nil
}

func (m *mockSettlementService) ListRecentTransfers(ctx context.Context, limit int) ([]domain.SettlementTransfer, error) {
	if m.listFunc != nil {
		return m.listFunc(ctx, limit)
	}
	return []domain.SettlementTransfer{}, nil
}

func (m *mockSettlementService) UpdateUserSplitConfig(ctx context.Context, userID uuid.UUID, req domain.UpdateUserSplitConfigRequest) error {
	if m.updateSplitFunc != nil {
		return m.updateSplitFunc(ctx, userID, req)
	}
	return nil
}

func (m *mockSettlementService) UpdatePurchaseShared(ctx context.Context, purchaseID uuid.UUID, isShared bool) error {
	if m.updateSharedFunc != nil {
		return m.updateSharedFunc(ctx, purchaseID, isShared)
	}
	return nil
}

func setupTestRouterSettlement(svc *mockSettlementService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	handler := &HTTPHandler{
		settlementService: svc,
	}
	r.Use(withCaller(&domain.User{ID: uuid.New(), Role: domain.UserRoleAdmin}))

	api := r.Group("/api/v1")
	{
		api.GET("/settlements/balance", handler.getHouseholdBalance)
		api.POST("/settlements/transfers", handler.createSettlementTransfer)
		api.GET("/settlements/transfers", handler.listSettlementTransfers)
		api.PATCH("/users/:id/split-config", handler.updateUserSplitConfig)
		api.PATCH("/purchases/:id/shared", handler.updatePurchaseShared)
	}
	return r
}

func TestGetHouseholdBalance_HTTP(t *testing.T) {
	userA := uuid.New()
	userB := uuid.New()

	mockSvc := &mockSettlementService{
		balanceFunc: func(ctx context.Context) (*domain.HouseholdBalanceView, error) {
			return &domain.HouseholdBalanceView{
				TotalSharedSpent: 800.00,
				UserBalances: []domain.UserBalanceDetail{
					{UserID: userA, UserName: "Morador A", CurrentBalance: 200.0, SharePercentage: 50.0},
					{UserID: userB, UserName: "Morador B", CurrentBalance: -200.0, SharePercentage: 50.0},
				},
				SuggestedTransfers: []domain.SuggestedTransfer{
					{
						FromUserID:   userB,
						FromUserName: "Morador B",
						ToUserID:     userA,
						ToUserName:   "Morador A",
						Amount:       200.0,
						PixKey:       "moradorA@banco.com",
						PixPayload:   "00020126...",
					},
				},
			}, nil
		},
	}

	r := setupTestRouterSettlement(mockSvc)
	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodGet, "/api/v1/settlements/balance", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperado status 200, obtido %d", w.Code)
	}

	var resp domain.HouseholdBalanceView
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("erro ao deserializar JSON: %v", err)
	}

	if resp.TotalSharedSpent != 800.00 {
		t.Errorf("esperado total 800, obtido %.2f", resp.TotalSharedSpent)
	}
	if len(resp.SuggestedTransfers) != 1 {
		t.Fatalf("esperado 1 transferência sugerida")
	}
	if resp.SuggestedTransfers[0].Amount != 200.0 {
		t.Errorf("esperado 200.0, obtido %.2f", resp.SuggestedTransfers[0].Amount)
	}
}

func TestCreateSettlementTransfer_HTTP(t *testing.T) {
	userA := uuid.New()
	userB := uuid.New()

	mockSvc := &mockSettlementService{
		createFunc: func(ctx context.Context, req domain.CreateTransferRequest, operatorID *uuid.UUID) (*domain.SettlementTransfer, error) {
			return &domain.SettlementTransfer{
				ID:            uuid.New(),
				FromUserID:    req.FromUserID,
				ToUserID:      req.ToUserID,
				Amount:        req.Amount,
				PaymentMethod: "PIX",
				TransferredAt: time.Now(),
				CreatedAt:     time.Now(),
			}, nil
		},
	}

	r := setupTestRouterSettlement(mockSvc)
	payload := domain.CreateTransferRequest{
		FromUserID:    userB,
		ToUserID:      userA,
		Amount:        200.00,
		PaymentMethod: "PIX",
	}
	body, _ := json.Marshal(payload)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPost, "/api/v1/settlements/transfers", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Fatalf("esperado status 201, obtido %d: %s", w.Code, w.Body.String())
	}
}

func TestUpdateUserSplitConfig_HTTP(t *testing.T) {
	userID := uuid.New()

	called := false
	mockSvc := &mockSettlementService{
		updateSplitFunc: func(ctx context.Context, id uuid.UUID, req domain.UpdateUserSplitConfigRequest) error {
			called = true
			if id != userID {
				t.Errorf("esperado userID %s, obtido %s", userID, id)
			}
			if req.SplitWeight != 1.5 {
				t.Errorf("esperado split_weight 1.5, obtido %.2f", req.SplitWeight)
			}
			return nil
		},
	}

	r := setupTestRouterSettlement(mockSvc)
	payload := domain.UpdateUserSplitConfigRequest{
		PixKey:      "11999999999",
		PixKeyType:  "PHONE",
		PixCity:     "SAO PAULO",
		SplitWeight: 1.5,
	}
	body, _ := json.Marshal(payload)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPatch, "/api/v1/users/"+userID.String()+"/split-config", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperado status 200, obtido %d: %s", w.Code, w.Body.String())
	}
	if !called {
		t.Errorf("updateSplitFunc não foi chamado")
	}
}

func TestUpdatePurchaseShared_HTTP(t *testing.T) {
	purchaseID := uuid.New()

	called := false
	mockSvc := &mockSettlementService{
		updateSharedFunc: func(ctx context.Context, id uuid.UUID, isShared bool) error {
			called = true
			if isShared != false {
				t.Errorf("esperado isShared false")
			}
			return nil
		},
	}

	r := setupTestRouterSettlement(mockSvc)
	payload := domain.TogglePurchaseSharedRequest{
		IsShared: false,
	}
	body, _ := json.Marshal(payload)

	w := httptest.NewRecorder()
	req, _ := http.NewRequest(http.MethodPatch, "/api/v1/purchases/"+purchaseID.String()+"/shared", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("esperado status 200, obtido %d: %s", w.Code, w.Body.String())
	}
	if !called {
		t.Errorf("updateSharedFunc não foi chamado")
	}
}
