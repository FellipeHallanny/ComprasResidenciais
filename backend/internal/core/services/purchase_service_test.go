package services_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"
	"ComprasResidenciais/internal/core/services"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"
)

type mockPurchaseRepo struct {
	ports.PurchaseRepository
	purchase *domain.Purchase
}

func (m *mockPurchaseRepo) CreatePurchase(ctx context.Context, p *domain.Purchase) error {
	cp := *p
	cp.Items = append([]domain.PurchaseItem(nil), p.Items...)
	m.purchase = &cp
	return nil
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

func (m *mockPurchaseRepo) UpdateDraftMetadata(ctx context.Context, id, userID uuid.UUID, origin domain.PurchaseOrigin) error {
	if m.purchase == nil || m.purchase.ID != id || m.purchase.Status != domain.PurchaseStatusDraft {
		return pgx.ErrNoRows
	}
	if userID != uuid.Nil {
		m.purchase.UserID = userID
	}
	if origin != "" {
		m.purchase.Origin = origin
	}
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

func (m *mockUserRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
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

func (m *mockStoreRepo) FindOrCreateByName(ctx context.Context, name, cnpj string) (*domain.Store, error) {
	if m.store != nil {
		return m.store, nil
	}
	return &domain.Store{ID: uuid.New(), Name: name, CNPJ: cnpj}, nil
}

type mockProductRepo struct {
	ports.CanonicalProductRepository
	mu              sync.Mutex
	byNormName      map[string]*domain.CanonicalProduct
	nearestProduct  *domain.CanonicalProduct
	nearestSim      float32
	nearestErr      error
	createdProducts []*domain.CanonicalProduct
}

func (m *mockProductRepo) FindNearestByEmbedding(ctx context.Context, embedding pgvector.Vector, baseUnit string, minSimilarity float32) (*domain.CanonicalProduct, float32, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.nearestErr != nil {
		return nil, 0, m.nearestErr
	}
	if m.nearestProduct != nil && m.nearestSim >= minSimilarity {
		if baseUnit != "" && m.nearestProduct.BaseUnit != "" && !strings.EqualFold(m.nearestProduct.BaseUnit, baseUnit) {
			return nil, 0, pgx.ErrNoRows
		}
		return m.nearestProduct, m.nearestSim, nil
	}
	return nil, m.nearestSim, pgx.ErrNoRows
}

func (m *mockProductRepo) FindByNormalizedName(ctx context.Context, normalizedName, baseUnit string) (*domain.CanonicalProduct, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.byNormName != nil {
		if p, ok := m.byNormName[normalizedName]; ok {
			if baseUnit != "" && p.BaseUnit != "" && !strings.EqualFold(p.BaseUnit, baseUnit) {
				return nil, pgx.ErrNoRows
			}
			return p, nil
		}
	}
	return nil, pgx.ErrNoRows
}

func (m *mockProductRepo) Create(ctx context.Context, product *domain.CanonicalProduct) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.createdProducts = append(m.createdProducts, product)
	if m.byNormName == nil {
		m.byNormName = make(map[string]*domain.CanonicalProduct)
	}
	// Simula persistência imediata para validar deduplicação em chamadas concorrentes
	m.nearestProduct = product
	m.nearestSim = 1.0
	return nil
}

func (m *mockProductRepo) SearchByName(ctx context.Context, query string) ([]domain.CanonicalProduct, error) {
	return nil, nil
}

type mockReceiptParser struct {
	parsed *ports.ParsedReceipt
}

func (m *mockReceiptParser) ParseReceipt(ctx context.Context, fileBytes []byte, mimeType string) (*ports.ParsedReceipt, error) {
	return m.parsed, nil
}

type mockEmbedder struct {
	vec pgvector.Vector
	err error
}

func (m *mockEmbedder) GenerateEmbedding(ctx context.Context, text string) (pgvector.Vector, error) {
	if m.err != nil {
		return pgvector.Vector{}, m.err
	}
	return m.vec, nil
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

func TestPurchaseService_ProcessReceiptFile_DraftReadOnlyAndSemanticMatching(t *testing.T) {
	ctx := context.Background()
	existingRiceID := uuid.New()
	existingMilkID := uuid.New()

	pRepo := &mockPurchaseRepo{}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: uuid.New(), Name: "Mercado Teste"}}
	uRepo := &mockUserRepo{user: &domain.User{ID: uuid.New(), Name: "Morador"}}
	prodRepo := &mockProductRepo{
		byNormName: map[string]*domain.CanonicalProduct{
			"arroz tio joao": {ID: existingRiceID, Name: "Arroz Tio João", BaseUnit: "kg"},
		},
		nearestProduct: &domain.CanonicalProduct{ID: existingMilkID, Name: "Leite Integral", BaseUnit: "L"},
		nearestSim:     0.80, // Exatamente no threshold calibrado (0.80)
	}
	parser := &mockReceiptParser{
		parsed: &ports.ParsedReceipt{
			StoreName:   "Mercado Teste",
			PurchasedAt: time.Now(),
			Items: []ports.ParsedReceiptItem{
				{
					RawDescription: "ARR TIO JOAO TIPO 1 5KG",
					CanonicalName:  "Arroz Tio João",
					Quantity:       1,
					PackageSize:    5,
					PackageUnit:    "kg",
					TotalPrice:     29.90,
				},
				{
					RawDescription: "LEITE INT PIRAC 1L",
					CanonicalName:  "Leite Integral Piracanjuba",
					Quantity:       2,
					PackageSize:    1,
					PackageUnit:    "L",
					TotalPrice:     11.00,
				},
			},
		},
	}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.1, 0.2, 0.3})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, parser, nil, embedder)
	draft, err := svc.ProcessReceiptFile(ctx, []byte("fake-jpg"), "image/jpeg")
	if err != nil {
		t.Fatalf("ProcessReceiptFile falhou: %v", err)
	}

	if draft.Status != domain.PurchaseStatusDraft {
		t.Fatalf("esperava status DRAFT, obteve %s", draft.Status)
	}
	if !draft.IsShared {
		t.Fatalf("esperava IsShared=true por padrão no rascunho")
	}
	if len(prodRepo.createdProducts) != 0 {
		t.Fatalf("rascunho não deveria criar novos produtos canônicos, criou %d", len(prodRepo.createdProducts))
	}
	if draft.Items[0].CanonicalProductID == nil || *draft.Items[0].CanonicalProductID != existingRiceID {
		t.Errorf("item 0 deveria ter feito match via nome normalizado com %s, obteve %v", existingRiceID, draft.Items[0].CanonicalProductID)
	}
	if draft.Items[0].CanonicalProductName != "Arroz Tio João" {
		t.Errorf("item 0 deveria preencher CanonicalProductName, obteve %q", draft.Items[0].CanonicalProductName)
	}
	if draft.Items[1].CanonicalProductID == nil || *draft.Items[1].CanonicalProductID != existingMilkID {
		t.Errorf("item 1 deveria ter feito match semântico com threshold 0.80 (%s), obteve %v", existingMilkID, draft.Items[1].CanonicalProductID)
	}
	if draft.Items[1].CanonicalProductName != "Leite Integral" {
		t.Errorf("item 1 deveria preencher CanonicalProductName, obteve %q", draft.Items[1].CanonicalProductName)
	}
}

func TestPurchaseService_ProcessReceiptFile_DoesNotCreateNewProductInDraft(t *testing.T) {
	ctx := context.Background()

	pRepo := &mockPurchaseRepo{}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: uuid.New(), Name: "Mercado Teste"}}
	prodRepo := &mockProductRepo{
		nearestSim: 0.40, // Abaixo de 0.58
	}
	parser := &mockReceiptParser{
		parsed: &ports.ParsedReceipt{
			StoreName:   "Mercado Teste",
			PurchasedAt: time.Now(),
			Items: []ports.ParsedReceiptItem{
				{
					RawDescription: "PALMITO PUPUNHA 300G",
					Quantity:       1,
					PackageSize:    300,
					PackageUnit:    "g",
					TotalPrice:     18.50,
				},
			},
		},
	}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.5, 0.5})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, nil, parser, nil, embedder)
	draft, err := svc.ProcessReceiptFile(ctx, []byte("fake-jpg"), "image/jpeg")
	if err != nil {
		t.Fatalf("ProcessReceiptFile falhou: %v", err)
	}

	if len(prodRepo.createdProducts) != 0 {
		t.Fatalf("rascunho não pode criar produtos canônicos novos; criou %d", len(prodRepo.createdProducts))
	}
	if draft.Items[0].CanonicalProductID != nil {
		t.Fatalf("item sem match em rascunho deveria manter CanonicalProductID=nil, obteve %v", draft.Items[0].CanonicalProductID)
	}
}

func TestPurchaseService_ConfirmPurchase_DoesNotCreateDuplicateOnPgvectorError(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	storeID := uuid.New()
	purchaseID := uuid.New()

	draft := &domain.Purchase{
		ID:          purchaseID,
		StoreID:     storeID,
		Status:      domain.PurchaseStatusDraft,
		Origin:      domain.PurchaseOriginTelegram,
		PurchasedAt: time.Now(),
		IsShared:    true,
		Items: []domain.PurchaseItem{
			{
				ID:             uuid.New(),
				PurchaseID:     purchaseID,
				RawDescription: "CAFE PILAO 500G",
				Quantity:       1,
				PackageSize:    500,
				PackageUnit:    "g",
				TotalPrice:     22.00,
			},
		},
	}

	pRepo := &mockPurchaseRepo{purchase: draft}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: storeID, Name: "Mercado"}}
	prodRepo := &mockProductRepo{
		nearestErr: errors.New("pgvector codec scan error"),
	}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.1, 0.2})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, nil, nil, embedder)

	draft.UserID = userID
	confirmed, err := svc.ConfirmPurchase(ctx, draft)
	if err != nil {
		t.Fatalf("ConfirmPurchase falhou: %v", err)
	}
	if confirmed.Status != domain.PurchaseStatusConfirmed {
		t.Errorf("esperava status CONFIRMED, obteve %s", confirmed.Status)
	}
	if len(prodRepo.createdProducts) != 0 {
		t.Fatalf("erro real no pgvector não deve disparar criação silenciosa de produto duplicado; criou %d", len(prodRepo.createdProducts))
	}
}

func TestPurchaseService_ConfirmPurchase_RejectsAlreadyConfirmed(t *testing.T) {
	userID := uuid.New()
	purchaseID := uuid.New()
	stored := &domain.Purchase{ID: purchaseID, StoreID: uuid.New(), Status: domain.PurchaseStatusConfirmed, UserID: userID, TotalAmount: 50}

	pRepo := &mockPurchaseRepo{purchase: stored}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	svc := services.NewPurchaseService(pRepo, &mockProductRepo{}, &mockStoreRepo{}, uRepo, nil, nil, nil)

	// Tentativa de reescrever valor e itens de uma compra já confirmada pela rota de confirmação
	_, err := svc.ConfirmPurchase(context.Background(), &domain.Purchase{
		ID:     purchaseID,
		UserID: userID,
		Items:  []domain.PurchaseItem{{RawDescription: "X", Quantity: 1, PackageSize: 1, PackageUnit: "un", TotalPrice: 1}},
	})
	if err == nil {
		t.Fatal("esperava erro ao confirmar compra já confirmada")
	}
	if stored.TotalAmount != 50 {
		t.Fatalf("compra confirmada não pode ser alterada; total virou %.2f", stored.TotalAmount)
	}
}

func TestPurchaseService_UpdateDraftMetadata(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	purchaseID := uuid.New()

	draft := &domain.Purchase{
		ID:     purchaseID,
		Status: domain.PurchaseStatusDraft,
		Origin: domain.PurchaseOriginLLM,
	}

	pRepo := &mockPurchaseRepo{purchase: draft}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Fellipe"}}
	svc := services.NewPurchaseService(pRepo, nil, nil, uRepo, nil, nil, nil)

	updated, err := svc.UpdateDraftMetadata(ctx, purchaseID, userID, domain.PurchaseOriginTelegram)
	if err != nil {
		t.Fatalf("UpdateDraftMetadata falhou: %v", err)
	}
	if updated.UserID != userID {
		t.Errorf("esperava UserID %s, obteve %s", userID, updated.UserID)
	}
	if updated.Origin != domain.PurchaseOriginTelegram {
		t.Errorf("esperava Origin TELEGRAM, obteve %s", updated.Origin)
	}
	if updated.Status != domain.PurchaseStatusDraft {
		t.Errorf("esperava Status DRAFT preservado, obteve %s", updated.Status)
	}
}

func TestPurchaseService_ConfirmPurchase_SerializesConcurrentCreateWithoutDuplicates(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	storeID := uuid.New()
	purchaseID := uuid.New()

	draft := &domain.Purchase{
		ID:          purchaseID,
		StoreID:     storeID,
		Status:      domain.PurchaseStatusDraft,
		Origin:      domain.PurchaseOriginTelegram,
		PurchasedAt: time.Now(),
		IsShared:    true,
		Items: []domain.PurchaseItem{
			{
				ID:             uuid.New(),
				PurchaseID:     purchaseID,
				RawDescription: "ARROZ TIO JOAO 5KG",
				Quantity:       1,
				PackageSize:    5,
				PackageUnit:    "kg",
				TotalPrice:     28.00,
			},
			{
				ID:             uuid.New(),
				PurchaseID:     purchaseID,
				RawDescription: "ARROZ TIO JOAO PARBOILIZADO 1KG",
				Quantity:       1,
				PackageSize:    1,
				PackageUnit:    "kg",
				TotalPrice:     7.50,
			},
		},
	}

	pRepo := &mockPurchaseRepo{purchase: draft}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: storeID, Name: "Mercado"}}
	prodRepo := &mockProductRepo{}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.8, 0.6})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, nil, nil, embedder)
	draft.UserID = userID
	confirmed, err := svc.ConfirmPurchase(ctx, draft)
	if err != nil {
		t.Fatalf("ConfirmPurchase falhou: %v", err)
	}

	if len(prodRepo.createdProducts) != 1 {
		t.Fatalf("esperava exatamente 1 produto canônico criado para itens semanticamente iguais na mesma nota, obteve %d", len(prodRepo.createdProducts))
	}
	if confirmed.Items[0].CanonicalProductID == nil || confirmed.Items[1].CanonicalProductID == nil {
		t.Fatalf("ambos os itens deveriam estar vinculados a um produto canônico")
	}
	if *confirmed.Items[0].CanonicalProductID != *confirmed.Items[1].CanonicalProductID {
		t.Errorf("esperava ambos os itens vinculados ao mesmo produto canônico (%s vs %s)", *confirmed.Items[0].CanonicalProductID, *confirmed.Items[1].CanonicalProductID)
	}
}

func TestPurchaseService_CreateManualPurchase_PreservesPurchasedAt(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	storeID := uuid.New()
	expectedDate := time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)

	pRepo := &mockPurchaseRepo{}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: storeID, Name: "Feira"}}
	prodRepo := &mockProductRepo{}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.5, 0.5})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, nil, nil, embedder)

	created, err := svc.CreateManualPurchase(ctx, &domain.Purchase{
		UserID:      userID,
		StoreID:     storeID,
		PurchasedAt: expectedDate,
		IsShared:    true,
		Items: []domain.PurchaseItem{
			{
				RawDescription: "BANANA PRATA",
				Quantity:       1,
				PackageSize:    1,
				PackageUnit:    "kg",
				TotalPrice:     8.50,
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateManualPurchase falhou: %v", err)
	}
	if !created.PurchasedAt.Equal(expectedDate) {
		t.Errorf("esperava PurchasedAt %v preservado, obteve %v", expectedDate, created.PurchasedAt)
	}

	// Verifica também que um timestamp legado em meia-noite UTC (01/12 00:00Z) é normalizado para 12:00 BRT
	// para não cair fora do intervalo mensal [start, nextMonth) do GetGlobalSummary.
	legacyMidnight := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	createdLegacy, err := svc.CreateManualPurchase(ctx, &domain.Purchase{
		UserID:      userID,
		StoreID:     storeID,
		PurchasedAt: legacyMidnight,
		IsShared:    true,
		Items: []domain.PurchaseItem{
			{
				RawDescription: "MACA FUJI",
				Quantity:       1,
				PackageSize:    1,
				PackageUnit:    "kg",
				TotalPrice:     10.00,
			},
		},
	})
	if err != nil {
		t.Fatalf("CreateManualPurchase com data legada falhou: %v", err)
	}
	startDec, nextDec := domain.MonthBounds(time.Date(2026, 12, 3, 12, 0, 0, 0, domain.AppLocation()))
	if createdLegacy.PurchasedAt.Before(startDec) || !createdLegacy.PurchasedAt.Before(nextDec) {
		t.Errorf("esperava PurchasedAt normalizado (%v) dentro de dezembro [%v, %v)", createdLegacy.PurchasedAt, startDec, nextDec)
	}
}

func (m *mockPurchaseRepo) ExistsByFiscalKey(ctx context.Context, fiscalKey string) (bool, error) {
	return m.purchase != nil && m.purchase.FiscalKey == fiscalKey, nil
}

func TestPurchaseService_CreateManualPurchase_RejectsDuplicateFiscalKey(t *testing.T) {
	ctx := context.Background()
	key := "35240612345678000190650010000012341000012345"
	pRepo := &mockPurchaseRepo{purchase: &domain.Purchase{ID: uuid.New(), FiscalKey: key}}
	uRepo := &mockUserRepo{user: &domain.User{ID: uuid.New(), Name: "Morador"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: uuid.New(), Name: "Feira"}}
	svc := services.NewPurchaseService(pRepo, &mockProductRepo{}, sRepo, uRepo, nil, nil, &mockEmbedder{vec: pgvector.NewVector([]float32{0.5, 0.5})})

	_, err := svc.CreateManualPurchase(ctx, &domain.Purchase{
		UserID: uRepo.user.ID, StoreID: sRepo.store.ID, FiscalKey: key,
		Items: []domain.PurchaseItem{{RawDescription: "ARROZ", Quantity: 1, PackageSize: 1, PackageUnit: "kg", TotalPrice: 10}},
	})
	if !errors.Is(err, domain.ErrDuplicateFiscalKey) {
		t.Fatalf("esperava ErrDuplicateFiscalKey, veio %v", err)
	}
}

func TestPurchaseService_ConfirmPurchase_RespectsBaseUnitAndThreshold(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	storeID := uuid.New()
	purchaseID := uuid.New()
	coffeeID := uuid.New()

	draft := &domain.Purchase{
		ID:          purchaseID,
		StoreID:     storeID,
		Status:      domain.PurchaseStatusDraft,
		Origin:      domain.PurchaseOriginTelegram,
		PurchasedAt: time.Now(),
		IsShared:    true,
		Items: []domain.PurchaseItem{
			{
				ID:             uuid.New(),
				PurchaseID:     purchaseID,
				RawDescription: "CERVEJA PRAYA LAGER 330ML",
				Quantity:       6,
				PackageSize:    1,
				PackageUnit:    "un",
				TotalPrice:     36.00,
			},
		},
	}

	pRepo := &mockPurchaseRepo{purchase: draft}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: storeID, Name: "Mercado"}}
	prodRepo := &mockProductRepo{
		// Simula similaridade alta (0.85), mas unidade base incompatível ("kg" vs "un")
		nearestProduct: &domain.CanonicalProduct{ID: coffeeID, Name: "CAFÉ SANTA CLARA", BaseUnit: "kg"},
		nearestSim:     0.85,
	}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.1, 0.2, 0.3})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, nil, nil, embedder)
	draft.UserID = userID

	confirmed, err := svc.ConfirmPurchase(ctx, draft)
	if err != nil {
		t.Fatalf("ConfirmPurchase falhou: %v", err)
	}
	if len(prodRepo.createdProducts) != 1 {
		t.Fatalf("deveria criar novo produto canônico para unidade incompatível, criou %d", len(prodRepo.createdProducts))
	}
	if confirmed.Items[0].CanonicalProductID == nil || *confirmed.Items[0].CanonicalProductID == coffeeID {
		t.Fatalf("não deveria vincular cerveja (un) a café (kg)")
	}
	if confirmed.Items[0].CanonicalProductName != "CERVEJA PRAYA LAGER" {
		t.Errorf("esperava nome canônico limpo 'CERVEJA PRAYA LAGER', obteve %q", confirmed.Items[0].CanonicalProductName)
	}
}

func TestPurchaseService_ConfirmPurchase_NormalizedNameRespectsBaseUnit(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	storeID := uuid.New()
	purchaseID := uuid.New()
	cocaLiterID := uuid.New()

	draft := &domain.Purchase{
		ID:          purchaseID,
		StoreID:     storeID,
		Status:      domain.PurchaseStatusDraft,
		Origin:      domain.PurchaseOriginManual,
		PurchasedAt: time.Now(),
		IsShared:    true,
		Items: []domain.PurchaseItem{
			{
				ID:             uuid.New(),
				PurchaseID:     purchaseID,
				RawDescription: "COCA COLA ZERO",
				Quantity:       1,
				PackageSize:    1,
				PackageUnit:    "un",
				TotalPrice:     5.00,
			},
		},
	}

	pRepo := &mockPurchaseRepo{purchase: draft}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: storeID, Name: "Mercado"}}
	prodRepo := &mockProductRepo{
		byNormName: map[string]*domain.CanonicalProduct{
			"coca cola zero": {ID: cocaLiterID, Name: "COCA COLA ZERO", BaseUnit: "L"},
		},
	}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.1, 0.2, 0.3})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, nil, nil, embedder)
	draft.UserID = userID

	confirmed, err := svc.ConfirmPurchase(ctx, draft)
	if err != nil {
		t.Fatalf("ConfirmPurchase falhou: %v", err)
	}
	if len(prodRepo.createdProducts) != 1 {
		t.Fatalf("mesmo nome com base_unit diferente ('un' vs 'L') deveria criar produto separado, criou %d", len(prodRepo.createdProducts))
	}
	if confirmed.Items[0].CanonicalProductID == nil || *confirmed.Items[0].CanonicalProductID == cocaLiterID {
		t.Fatalf("não deveria vincular item em 'un' ao produto canônico em 'L'")
	}
}

func TestPurchaseService_ConfirmPurchase_SkipAutoMatchCreatesSeparateProduct(t *testing.T) {
	ctx := context.Background()
	userID := uuid.New()
	storeID := uuid.New()
	purchaseID := uuid.New()
	existingBreadID := uuid.New()

	draft := &domain.Purchase{
		ID:          purchaseID,
		StoreID:     storeID,
		Status:      domain.PurchaseStatusDraft,
		Origin:      domain.PurchaseOriginTelegram,
		PurchasedAt: time.Now(),
		IsShared:    true,
		Items: []domain.PurchaseItem{
			{
				ID:             uuid.New(),
				PurchaseID:     purchaseID,
				RawDescription: "PAO PANEVITA BRIOC",
				Quantity:       1,
				PackageSize:    1,
				PackageUnit:    "un",
				TotalPrice:     14.90,
				SkipAutoMatch:  true,
			},
		},
	}

	pRepo := &mockPurchaseRepo{purchase: draft}
	uRepo := &mockUserRepo{user: &domain.User{ID: userID, Name: "Morador"}}
	sRepo := &mockStoreRepo{store: &domain.Store{ID: storeID, Name: "Mercado"}}
	prodRepo := &mockProductRepo{
		nearestProduct: &domain.CanonicalProduct{ID: existingBreadID, Name: "PAO ARTESANAL TRADICIONAL PANEVITA", BaseUnit: "un"},
		nearestSim:     0.85, // acima do threshold 0.80 e mesma base_unit, mas SkipAutoMatch deve ignorar
	}
	embedder := &mockEmbedder{vec: pgvector.NewVector([]float32{0.1, 0.2, 0.3})}

	svc := services.NewPurchaseService(pRepo, prodRepo, sRepo, uRepo, nil, nil, embedder)
	draft.UserID = userID

	confirmed, err := svc.ConfirmPurchase(ctx, draft)
	if err != nil {
		t.Fatalf("ConfirmPurchase falhou: %v", err)
	}
	if len(prodRepo.createdProducts) != 1 {
		t.Fatalf("SkipAutoMatch=true deveria criar novo produto canônico, criou %d", len(prodRepo.createdProducts))
	}
	if confirmed.Items[0].CanonicalProductID == nil || *confirmed.Items[0].CanonicalProductID == existingBreadID {
		t.Fatalf("não deveria revincular ao produto rejeitado pelo usuário")
	}
}

type spyPantryService struct {
	ports.PantryService
	recalculated []uuid.UUID
}

func (s *spyPantryService) RecalculateProductConsumption(ctx context.Context, canonicalProductID uuid.UUID) error {
	s.recalculated = append(s.recalculated, canonicalProductID)
	return nil
}

func TestPurchaseService_DeletePurchase_RecalculatesPantry(t *testing.T) {
	ctx := context.Background()
	purchaseID := uuid.New()
	prodA := uuid.New()
	prodB := uuid.New()

	pRepo := &mockPurchaseRepo{
		purchase: &domain.Purchase{
			ID:     purchaseID,
			Status: domain.PurchaseStatusConfirmed,
			Items: []domain.PurchaseItem{
				{ID: uuid.New(), PurchaseID: purchaseID, CanonicalProductID: &prodA},
				{ID: uuid.New(), PurchaseID: purchaseID, CanonicalProductID: &prodB},
				{ID: uuid.New(), PurchaseID: purchaseID, CanonicalProductID: &prodA}, // duplicado
			},
		},
	}

	svc := services.NewPurchaseService(pRepo, nil, nil, nil, nil, nil, nil)
	pantrySpy := &spyPantryService{}
	svc.SetPantryService(pantrySpy)

	if err := svc.DeletePurchase(ctx, purchaseID); err != nil {
		t.Fatalf("DeletePurchase falhou: %v", err)
	}
	if len(pantrySpy.recalculated) != 2 {
		t.Fatalf("esperado recálculo de 2 produtos únicos, obtido %d: %v", len(pantrySpy.recalculated), pantrySpy.recalculated)
	}
}

func TestPurchaseService_DeletePurchaseItem_RecalculatesPantry(t *testing.T) {
	ctx := context.Background()
	purchaseID := uuid.New()
	itemID := uuid.New()
	prodA := uuid.New()
	prodB := uuid.New()

	pRepo := &mockPurchaseRepo{
		purchase: &domain.Purchase{
			ID:     purchaseID,
			Status: domain.PurchaseStatusConfirmed,
			Items: []domain.PurchaseItem{
				{ID: itemID, PurchaseID: purchaseID, TotalPrice: 10, CanonicalProductID: &prodA},
				{ID: uuid.New(), PurchaseID: purchaseID, TotalPrice: 20, CanonicalProductID: &prodB},
			},
		},
	}

	svc := services.NewPurchaseService(pRepo, nil, nil, nil, nil, nil, nil)
	pantrySpy := &spyPantryService{}
	svc.SetPantryService(pantrySpy)

	if _, err := svc.DeletePurchaseItem(ctx, purchaseID, itemID); err != nil {
		t.Fatalf("DeletePurchaseItem falhou: %v", err)
	}
	if len(pantrySpy.recalculated) != 1 || pantrySpy.recalculated[0] != prodA {
		t.Fatalf("esperado recálculo apenas de %s, obtido %v", prodA, pantrySpy.recalculated)
	}
}
