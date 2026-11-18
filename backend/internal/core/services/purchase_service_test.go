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

func (m *mockPurchaseRepo) DeletePurchase(ctx context.Context, id uuid.UUID) error {
	if m.purchase != nil && m.purchase.ID == id {
		m.purchase = nil
		return nil
	}
	return domain.ErrPurchaseNotFound
}

func (m *mockPurchaseRepo) DeletePurchaseItem(ctx context.Context, purchaseID, itemID uuid.UUID) (*domain.Purchase, error) {
	if m.purchase == nil || m.purchase.ID != purchaseID {
		return nil, domain.ErrPurchaseNotFound
	}
	var newItems []domain.PurchaseItem
	var found bool
	var newTotal float64
	for _, it := range m.purchase.Items {
		if it.ID == itemID {
			found = true
			continue
		}
		newItems = append(newItems, it)
		newTotal += it.TotalPrice
	}
	if !found {
		return nil, domain.ErrPurchaseNotFound
	}
	m.purchase.Items = newItems
	m.purchase.TotalAmount = newTotal
	return m.purchase, nil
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

func (m *mockProductRepo) SearchByName(ctx context.Context, query string) ([]domain.CanonicalProduct, error) {
	return nil, nil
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
				TotalPrice:     17.00, // 2x 8.50
			},
		},
	}

	result, err := svc.UpdatePurchase(ctx, updatedInput)
	if err != nil {
		t.Fatalf("UpdatePurchase falhou: %v", err)
	}

	// 1. TotalAmount recalculado
	expectedTotal := 25.50 + 17.00
	if result.TotalAmount != expectedTotal {
		t.Errorf("TotalAmount incorreto. Esperado: %.2f, Obtido: %.2f", expectedTotal, result.TotalAmount)
	}

	// 2. Normalização dos itens
	item1 := result.Items[0]
	if item1.UnitPrice != 25.50 || item1.NormalizedPrice != 5.10 {
		t.Errorf("Item 1 normalização falhou. UnitPrice: %.2f (esperado 25.50), Normalized: %.2f (esperado 5.10)", item1.UnitPrice, item1.NormalizedPrice)
	}

	item2 := result.Items[1]
	if item2.UnitPrice != 8.50 || item2.NormalizedPrice != 8.50 {
		t.Errorf("Item 2 normalização falhou. UnitPrice: %.2f (esperado 8.50), Normalized: %.2f (esperado 8.50)", item2.UnitPrice, item2.NormalizedPrice)
	}

	if item2.TotalUnits != 2.0 {
		t.Errorf("Item 2 TotalUnits incorreto. Esperado 2.0, Obtido: %.2f", item2.TotalUnits)
	}

	// 3. Status e timestamps
	if result.Status != domain.PurchaseStatusConfirmed {
		t.Errorf("Status deveria permanecer CONFIRMED, obteve: %v", result.Status)
	}
}

func TestPurchaseService_DeletePurchase(t *testing.T) {
	ctx := context.Background()
	purchaseID := uuid.New()

	existingPurchase := &domain.Purchase{
		ID:          purchaseID,
		TotalAmount: 50.00,
	}

	pRepo := &mockPurchaseRepo{purchase: existingPurchase}
	svc := services.NewPurchaseService(pRepo, nil, nil, nil, nil, nil, nil)

	// Tentativa com UUID nulo
	if err := svc.DeletePurchase(ctx, uuid.Nil); err == nil {
		t.Errorf("Esperava erro ao deletar com uuid.Nil")
	}

	// Deletar compra existente
	if err := svc.DeletePurchase(ctx, purchaseID); err != nil {
		t.Fatalf("DeletePurchase falhou: %v", err)
	}

	// Tentativa de deletar novamente (não encontrada)
	if err := svc.DeletePurchase(ctx, purchaseID); err == nil {
		t.Errorf("Esperava erro ao deletar compra já removida")
	}
}

func TestPurchaseService_DeletePurchaseItem(t *testing.T) {
	ctx := context.Background()
	purchaseID := uuid.New()
	itemID1 := uuid.New()
	itemID2 := uuid.New()

	existingPurchase := &domain.Purchase{
		ID:          purchaseID,
		TotalAmount: 40.00,
		Items: []domain.PurchaseItem{
			{ID: itemID1, PurchaseID: purchaseID, TotalPrice: 15.00},
			{ID: itemID2, PurchaseID: purchaseID, TotalPrice: 25.00},
		},
	}

	pRepo := &mockPurchaseRepo{purchase: existingPurchase}
	svc := services.NewPurchaseService(pRepo, nil, nil, nil, nil, nil, nil)

	// Tentativa com IDs nulos
	if _, err := svc.DeletePurchaseItem(ctx, uuid.Nil, itemID1); err == nil {
		t.Errorf("Esperava erro para purchaseID nulo")
	}
	if _, err := svc.DeletePurchaseItem(ctx, purchaseID, uuid.Nil); err == nil {
		t.Errorf("Esperava erro para itemID nulo")
	}

	// Remove item 1
	updated, err := svc.DeletePurchaseItem(ctx, purchaseID, itemID1)
	if err != nil {
		t.Fatalf("DeletePurchaseItem falhou: %v", err)
	}

	if len(updated.Items) != 1 {
		t.Errorf("Esperava 1 item restante, obteve %d", len(updated.Items))
	}
	if updated.TotalAmount != 25.00 {
		t.Errorf("TotalAmount recalculado incorreto. Esperado: 25.00, Obtido: %.2f", updated.TotalAmount)
	}
}
