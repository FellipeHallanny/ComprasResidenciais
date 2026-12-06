package services_test

import (
	"context"
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"
	"ComprasResidenciais/internal/core/services"

	"github.com/google/uuid"
)

type mockPantryRepo struct {
	items                   map[uuid.UUID]*domain.PantryItem
	history                 map[uuid.UUID][]ports.ProductPurchasePoint
	views                   []domain.PantryItemView
	pendingAlerts           []domain.PantryAlertItem
	markedAlerts            []uuid.UUID
	lastAlertTimes          map[uuid.UUID]time.Time
	singleHistoryQueryCount int
}

func newMockPantryRepo() *mockPantryRepo {
	return &mockPantryRepo{
		items:          make(map[uuid.UUID]*domain.PantryItem),
		history:        make(map[uuid.UUID][]ports.ProductPurchasePoint),
		views:          []domain.PantryItemView{},
		pendingAlerts:  []domain.PantryAlertItem{},
		markedAlerts:   []uuid.UUID{},
		lastAlertTimes: make(map[uuid.UUID]time.Time),
	}
}

func (m *mockPantryRepo) UpsertPantryItem(ctx context.Context, item *domain.PantryItem) error {
	m.items[item.CanonicalProductID] = item
	return nil
}

func (m *mockPantryRepo) GetByCanonicalProductID(ctx context.Context, canonicalProductID uuid.UUID) (*domain.PantryItem, error) {
	return m.items[canonicalProductID], nil
}

func (m *mockPantryRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.PantryItem, error) {
	for _, it := range m.items {
		if it.ID == id {
			return it, nil
		}
	}
	return nil, nil
}

func (m *mockPantryRepo) ListAllViews(ctx context.Context) ([]domain.PantryItemView, error) {
	return m.views, nil
}

func (m *mockPantryRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.PantryItemStatus) error {
	for _, it := range m.items {
		if it.ID == id {
			it.Status = status
			return nil
		}
	}
	return nil
}

func (m *mockPantryRepo) ToggleMonitored(ctx context.Context, id uuid.UUID, isMonitored bool) error {
	for _, it := range m.items {
		if it.ID == id {
			it.IsMonitored = isMonitored
			return nil
		}
	}
	return nil
}

func (m *mockPantryRepo) ListItemsPendingAlert(ctx context.Context, horizonDays int) ([]domain.PantryAlertItem, error) {
	return m.pendingAlerts, nil
}

func (m *mockPantryRepo) MarkAlertSent(ctx context.Context, id uuid.UUID, alertedAt time.Time) error {
	m.markedAlerts = append(m.markedAlerts, id)
	m.lastAlertTimes[id] = alertedAt
	return nil
}

func (m *mockPantryRepo) GetProductPurchaseHistory(ctx context.Context, canonicalProductID uuid.UUID) ([]ports.ProductPurchasePoint, error) {
	m.singleHistoryQueryCount++
	return m.history[canonicalProductID], nil
}

func (m *mockPantryRepo) GetAllProductsPurchaseHistory(ctx context.Context) (map[uuid.UUID][]ports.ProductPurchasePoint, error) {
	out := make(map[uuid.UUID][]ports.ProductPurchasePoint, len(m.history))
	for k, v := range m.history {
		out[k] = v
	}
	return out, nil
}

func (m *mockPantryRepo) ListAllPantryItems(ctx context.Context) (map[uuid.UUID]*domain.PantryItem, error) {
	out := make(map[uuid.UUID]*domain.PantryItem, len(m.items))
	for k, v := range m.items {
		out[k] = v
	}
	return out, nil
}

type mockNotifier struct {
	sentAlerts []domain.PantryAlertItem
}

func (n *mockNotifier) SendPantryAlert(ctx context.Context, alert domain.PantryAlertItem) error {
	n.sentAlerts = append(n.sentAlerts, alert)
	return nil
}

func TestPantryService_RecalculateProductConsumption_SinglePurchase(t *testing.T) {
	repo := newMockPantryRepo()
	svc := services.NewPantryService(repo, nil)

	productID := uuid.New()
	t1 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	repo.history[productID] = []ports.ProductPurchasePoint{
		{
			PurchasedAt: t1,
			TotalUnits:  1.0,
			Quantity:    1.0,
			PackageSize: 1.0,
			PackageUnit: "kg",
		},
	}

	err := svc.RecalculateProductConsumption(context.Background(), productID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	item := repo.items[productID]
	if item == nil {
		t.Fatalf("expected pantry item to be created")
	}

	if item.Status != domain.PantryStatusInStock {
		t.Errorf("expected status IN_STOCK for single purchase, got %s", item.Status)
	}
	if item.LastPurchaseQuantity == nil || *item.LastPurchaseQuantity != 1.0 {
		t.Errorf("expected LastPurchaseQuantity 1.0, got %v", item.LastPurchaseQuantity)
	}
}

func TestPantryService_RecalculateProductConsumption_BurnRate(t *testing.T) {
	repo := newMockPantryRepo()
	svc := services.NewPantryService(repo, nil)

	productID := uuid.New()
	// Compra 1: 01/Nov com 0.5kg
	// Compra 2: 19/Nov (18 dias depois) com 1.0kg
	t1 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 19, 10, 0, 0, 0, time.UTC)

	repo.history[productID] = []ports.ProductPurchasePoint{
		{PurchasedAt: t1, TotalUnits: 0.5, Quantity: 1.0, PackageSize: 0.5, PackageUnit: "kg"},
		{PurchasedAt: t2, TotalUnits: 1.0, Quantity: 2.0, PackageSize: 0.5, PackageUnit: "kg"},
	}

	err := svc.RecalculateProductConsumption(context.Background(), productID)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	item := repo.items[productID]
	if item == nil {
		t.Fatalf("expected pantry item to be created")
	}

	// Consumo: 0.5kg consumidos em 18 dias -> taxa = 0.5 / 18 = ~0.0277 kg/dia
	// Previsão para a 2ª compra de 1.0kg: 1.0 / 0.0277 = ~36 dias a partir de 19/Nov
	if item.DailyConsumptionRate == nil {
		t.Fatalf("expected DailyConsumptionRate to be calculated")
	}

	expectedRate := 0.5 / 18.0
	diff := *item.DailyConsumptionRate - expectedRate
	if diff < -0.001 || diff > 0.001 {
		t.Errorf("expected daily rate around %f, got %f", expectedRate, *item.DailyConsumptionRate)
	}

	if item.PredictedDepletionAt == nil {
		t.Fatalf("expected PredictedDepletionAt to be set")
	}

	// 19/Nov + 36 dias = 25/Dez
	expectedDepletion := t2.Add(36 * 24 * time.Hour)
	timeDiff := item.PredictedDepletionAt.Sub(expectedDepletion)
	if timeDiff < -24*time.Hour || timeDiff > 24*time.Hour {
		t.Errorf("expected predicted depletion near %v, got %v", expectedDepletion, *item.PredictedDepletionAt)
	}
}

func TestPantryService_CheckAndDispatchPantryAlerts(t *testing.T) {
	repo := newMockPantryRepo()
	notifier := &mockNotifier{}
	svc := services.NewPantryService(repo, notifier)

	pantryItemID := uuid.New()
	canonicalID := uuid.New()
	repo.pendingAlerts = []domain.PantryAlertItem{
		{
			PantryItemID:        pantryItemID.String(),
			CanonicalProductID:  canonicalID.String(),
			ProductName:         "Café Tradicional",
			DaysRemaining:       2,
			LowestPricePerUnit:  16.90,
			CheapestStoreName:   "Atacadão",
			CheapestPackageInfo: "500g",
		},
	}

	alerts, err := svc.CheckAndDispatchPantryAlerts(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(alerts) != 1 {
		t.Fatalf("expected 1 alert returned, got %d", len(alerts))
	}

	if len(notifier.sentAlerts) != 1 {
		t.Fatalf("expected 1 alert sent via notifier, got %d", len(notifier.sentAlerts))
	}

	if notifier.sentAlerts[0].ProductName != "Café Tradicional" {
		t.Errorf("expected alert for 'Café Tradicional', got '%s'", notifier.sentAlerts[0].ProductName)
	}

	if len(repo.markedAlerts) != 1 || repo.markedAlerts[0] != pantryItemID {
		t.Errorf("expected alert to be marked as sent for %v", pantryItemID)
	}
}

func TestPantryService_ListPantryItems_PreservesManualOverride(t *testing.T) {
	repo := newMockPantryRepo()
	svc := services.NewPantryService(repo, nil)

	productID := uuid.New()
	pantryID := uuid.New()
	lastPurchase := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	manualOverride := time.Date(2026, 11, 10, 10, 0, 0, 0, time.UTC) // Depois da compra
	daysRemaining := 15                                              // Matematicamente ainda teria 15 dias

	repo.views = []domain.PantryItemView{
		{
			ID:                 pantryID.String(),
			CanonicalProductID: productID.String(),
			ProductName:        "Café em Grãos",
			Status:             domain.PantryStatusOutOfStock, // Marcado manualmente como Esgotado!
			IsMonitored:        true,
			LastPurchasedAt:    &lastPurchase,
			ManualOverrideAt:   &manualOverride,
			DaysRemaining:      &daysRemaining,
			AlertThresholdDays: 3,
			LowestPricePerUnit: 20.0,
			CheapestStoreName:  "Mercado X",
		},
	}

	items, err := svc.ListPantryItems(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(items))
	}

	// O status DEVE continuar OUT_OF_STOCK (respeitando o override manual), e não virar IN_STOCK
	if items[0].Status != domain.PantryStatusOutOfStock {
		t.Errorf("expected status OUT_OF_STOCK preserved from manual override, got %s", items[0].Status)
	}
}

func TestPantryService_RecalculateProductConsumption_ClearsStaleOnDeletion(t *testing.T) {
	repo := newMockPantryRepo()
	svc := services.NewPantryService(repo, nil)

	productID := uuid.New()
	t1 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)

	// Primeiro calcula com 2 compras para preencher avg_cycle_days, daily_rate e predicted_depletion_at
	repo.history[productID] = []ports.ProductPurchasePoint{
		{PurchasedAt: t1, TotalUnits: 1.0, Quantity: 1.0, PackageSize: 1.0, PackageUnit: "kg"},
		{PurchasedAt: t2, TotalUnits: 1.0, Quantity: 1.0, PackageSize: 1.0, PackageUnit: "kg"},
	}
	if err := svc.RecalculateProductConsumption(context.Background(), productID); err != nil {
		t.Fatalf("unexpected error with 2 purchases: %v", err)
	}
	if repo.items[productID].PredictedDepletionAt == nil {
		t.Fatalf("expected PredictedDepletionAt to be set with 2 purchases")
	}

	// Ao excluir uma compra (restou apenas 1), previsões derivadas devem ser zeradas
	repo.history[productID] = repo.history[productID][:1]
	if err := svc.RecalculateProductConsumption(context.Background(), productID); err != nil {
		t.Fatalf("unexpected error with 1 purchase: %v", err)
	}
	item := repo.items[productID]
	if item.AvgCycleDays != nil || item.DailyConsumptionRate != nil || item.PredictedDepletionAt != nil {
		t.Errorf("expected derived predictions cleared when history drops to 1, got avg=%v rate=%v pred=%v",
			item.AvgCycleDays, item.DailyConsumptionRate, item.PredictedDepletionAt)
	}
	if item.LastPurchasedAt == nil || !item.LastPurchasedAt.Equal(t1) {
		t.Errorf("expected LastPurchasedAt=%v, got %v", t1, item.LastPurchasedAt)
	}

	// Ao excluir a última compra (histórico vazio), até LastPurchasedAt e LastPurchaseQuantity devem ser limpos
	repo.history[productID] = nil
	if err := svc.RecalculateProductConsumption(context.Background(), productID); err != nil {
		t.Fatalf("unexpected error with 0 purchases: %v", err)
	}
	item = repo.items[productID]
	if item.LastPurchasedAt != nil || item.LastPurchaseQuantity != nil || item.PredictedDepletionAt != nil {
		t.Errorf("expected all purchase stats cleared when history is empty, got last=%v qty=%v pred=%v",
			item.LastPurchasedAt, item.LastPurchaseQuantity, item.PredictedDepletionAt)
	}
	if item.Status != domain.PantryStatusInStock {
		t.Errorf("expected status reset to IN_STOCK when history is empty, got %s", item.Status)
	}
}

func TestPantryService_CheckAndDispatchPantryAlerts_NilNotifierDoesNotMarkSent(t *testing.T) {
	repo := newMockPantryRepo()
	svc := services.NewPantryService(repo, nil)

	pantryItemID := uuid.New()
	repo.pendingAlerts = []domain.PantryAlertItem{
		{
			PantryItemID:       pantryItemID.String(),
			CanonicalProductID: uuid.New().String(),
			ProductName:        "Arroz 5kg",
			DaysRemaining:      1,
		},
	}

	alerts, err := svc.CheckAndDispatchPantryAlerts(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(alerts) != 0 {
		t.Errorf("expected 0 dispatched alerts when notifier is nil, got %d", len(alerts))
	}
	if len(repo.markedAlerts) != 0 {
		t.Errorf("expected MarkAlertSent not to be called when notifier is nil, got %d calls", len(repo.markedAlerts))
	}
}

func TestPantryService_RecalculateAllPantryItems_BatchWithoutNPlusOne(t *testing.T) {
	repo := newMockPantryRepo()
	svc := services.NewPantryService(repo, nil)

	activeID := uuid.New()
	staleID := uuid.New()
	t1 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 11, 11, 10, 0, 0, 0, time.UTC)

	repo.history[activeID] = []ports.ProductPurchasePoint{
		{PurchasedAt: t1, TotalUnits: 1.0},
		{PurchasedAt: t2, TotalUnits: 1.0},
	}
	oldPred := t2.Add(5 * 24 * time.Hour)
	repo.items[staleID] = &domain.PantryItem{
		ID:                   uuid.New(),
		CanonicalProductID:   staleID,
		IsMonitored:          true,
		Status:               domain.PantryStatusRunningLow,
		LastPurchasedAt:      &t1,
		PredictedDepletionAt: &oldPred,
	}

	if err := svc.RecalculateAllPantryItems(context.Background()); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if repo.singleHistoryQueryCount != 0 {
		t.Errorf("expected 0 per-product history queries in batch recalc, got %d", repo.singleHistoryQueryCount)
	}
	if repo.items[activeID] == nil || repo.items[activeID].PredictedDepletionAt == nil {
		t.Errorf("expected active product pantry item to be calculated")
	}
	if repo.items[staleID].PredictedDepletionAt != nil || repo.items[staleID].LastPurchasedAt != nil {
		t.Errorf("expected stale pantry item without history to be cleared")
	}
}
