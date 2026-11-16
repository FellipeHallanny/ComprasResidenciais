package services_test

import (
	"context"
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"
	"ComprasResidenciais/internal/core/services"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

type mockPurchaseRepo struct {
	ports.PurchaseRepository
	purchase *domain.Purchase
}

func (m *mockPurchaseRepo) GetPurchaseByID(ctx context.Context, id uuid.UUID) (*domain.Purchase, error) {
	if m.purchase != nil && m.purchase.ID == id {
		return m.purchase, nil
	}
	return nil, domain.ErrPurchaseNotFound
}

func (m *mockPurchaseRepo) UpdatePurchase(ctx context.Context, p *domain.Purchase) error {
	m.purchase = p
	return nil
}

type mockUserRepo struct {
	ports.UserRepository
	user *domain.User
}

func (m *mockUserRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	if m.user != nil && m.user.ID == id {
		return m.user, nil
	}
	return nil, domain.ErrUserNotFound
}

type mockStoreRepo struct {
	ports.StoreRepository
	store *domain.Store
}

func (m *mockStoreRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Store, error) {
	if m.store != nil && m.store.ID == id {
		return m.store, nil
	}
	return nil, domain.ErrStoreNotFound
}

type mockProductRepo struct {
	ports.CanonicalProductRepository
}

func (m *mockProductRepo) FindNearestByEmbedding(ctx context.Context, embedding pgvector.Vector, minSimilarity float32) (*domain.CanonicalProduct, float32, error) {
	return nil, 0, nil
}

func (m *mockProductRepo) Create(ctx context.Context, product *domain.CanonicalProduct) error {
	return nil
}

func TestPurchaseService_UpdatePurchase_RecalculatesTotalAndNormalizes(t *testing.T) {
	ctx := context.Background()
	purchaseID := uuid.New()
	userID := uuid.New()
	storeID := uuid.New()

	existingPurchase := &domain.Purchase{
		ID:          purchaseID,
		UserID:      userID,
		StoreID:     storeID,
		TotalAmount: 150.00, // Valor errado anterior
		Status:      domain.PurchaseStatusConfirmed,
		Origin:      domain.PurchaseOriginManual,
		PurchasedAt: time.Now(),
		Items: []domain.PurchaseItem{
			{
				ID:             uuid.New(),
				PurchaseID:     purchaseID,
				RawDescription: "ARROZ TIPO 1 5KG",
				Quantity:       1.0,
				PackageSize:    5.0,
				PackageUnit:    "kg",
				TotalPrice:     150.00, // Usuário digitou 150.00 por engano
			},
		},
	}

	pRepo := &mockPurchaseRepo{purchase: existingPurchase}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Admin"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: storeID, Name: "Mercado Central"}}
	prodRepo := &mockProductRepo{}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, nil, nil, nil)

	// Admin corrige o item: o preço correto era R$ 25.50 e adiciona um segundo item de R$ 10.00
	updatedInput := &domain.Purchase{
		ID:      purchaseID,
		UserID:  userID,
		StoreID: storeID,
		Items: []domain.PurchaseItem{
			{
				ID:             existingPurchase.Items[0].ID,
				RawDescription: "ARROZ TIPO 1 5KG",
				Quantity:       1.0,
				PackageSize:    5.0,
				PackageUnit:    "kg",
				TotalPrice:     25.50, // Corrigido!
			},
			{
				RawDescription: "FEIJÃO CARIOCA 1KG",
				Quantity:       2.0,
				PackageSize:    1.0,
				PackageUnit:    "kg",
				TotalPrice:     16.00, // 2 pacotes por 16.00 total
			},
		},
	}

	result, err := svc.UpdatePurchase(ctx, updatedInput)
	if err != nil {
		t.Fatalf("UpdatePurchase failed: %v", err)
	}

	// 1. O total da nota deve ser a soma dos itens corrigidos: 25.50 + 16.00 = 41.50
	expectedTotal := 41.50
	if result.TotalAmount != expectedTotal {
		t.Errorf("expected TotalAmount %f, got %f", expectedTotal, result.TotalAmount)
	}

	// 2. O primeiro item deve ter preço normalizado por kg recalculado: 25.50 / 5.0 = 5.10 / kg
	if len(result.Items) != 2 {
		t.Fatalf("expected 2 items, got %d", len(result.Items))
	}

	firstItem := result.Items[0]
	if firstItem.NormalizedPrice != 5.10 {
		t.Errorf("expected item[0] NormalizedPrice 5.10, got %f", firstItem.NormalizedPrice)
	}

	// 3. O segundo item (feijão): TotalUnits = 2.0 * 1.0 = 2.0kg. NormalizedPrice = 16.00 / 2.0 = 8.00 / kg
	secondItem := result.Items[1]
	if secondItem.NormalizedPrice != 8.00 {
		t.Errorf("expected item[1] NormalizedPrice 8.00, got %f", secondItem.NormalizedPrice)
	}
}
