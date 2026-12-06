package postgres

import (
	"context"
	"os"
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

// Roda só com TEST_DATABASE_URL apontando para um banco descartável (pgvector/pgvector:pg16):
// as migrações rodam nele e os dados criados ficam lá.
func newTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	ctx := context.Background()
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS vector`); err != nil {
			return err
		}
		return pgxvec.RegisterTypes(ctx, conn)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := RunAutoMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestIntegration_DiscountFlowsIntoSettlementAndItemDeletion(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	user := &domain.User{ID: uuid.New(), Name: "Teste " + uuid.NewString()[:8], Email: uuid.NewString() + "@teste.local"}
	if err := NewUserRepository(pool).Create(ctx, user); err != nil {
		t.Fatal(err)
	}

	// Mesmo CNPJ com outra formatação e outro nome tem de achar a mesma loja
	cnpj := "12" + uuid.NewString()[:6]
	stores := NewStoreRepository(pool)
	store, err := stores.FindOrCreateByName(ctx, "Loja "+cnpj, cnpj[:2]+"."+cnpj[2:])
	if err != nil {
		t.Fatal(err)
	}
	again, err := stores.FindOrCreateByName(ctx, "LOJA "+cnpj+" LTDA", cnpj)
	if err != nil {
		t.Fatal(err)
	}
	if again.ID != store.ID {
		t.Fatalf("CNPJ igual criou loja nova: %s != %s", again.ID, store.ID)
	}

	now := time.Now()
	p := &domain.Purchase{
		ID: uuid.New(), UserID: user.ID, StoreID: store.ID, PurchasedAt: now, CreatedAt: now, UpdatedAt: now,
		Status: domain.PurchaseStatusConfirmed, Origin: domain.PurchaseOriginManual, IsShared: true,
		Discount: 5, TotalAmount: 85, // (60-0) + (40-10) - 5
		Items: []domain.PurchaseItem{
			{RawDescription: "A", Quantity: 1, PackageSize: 1, PackageUnit: "un", TotalUnits: 1, TotalPrice: 60, UnitPrice: 60, NormalizedPrice: 60},
			{RawDescription: "B", Quantity: 1, PackageSize: 1, PackageUnit: "un", TotalUnits: 1, TotalPrice: 40, UnitPrice: 40, NormalizedPrice: 40, Discount: 10},
		},
	}
	purchases := NewPurchaseRepository(pool)
	if err := purchases.CreatePurchase(ctx, p); err != nil {
		t.Fatal(err)
	}

	_, spending, _, err := NewSettlementRepository(pool).GetCumulativeData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if got := spending[user.ID]; got != 85 {
		t.Fatalf("gasto no rateio = %.2f, esperado 85.00", got)
	}

	updated, err := purchases.DeletePurchaseItem(ctx, p.ID, p.Items[1].ID)
	if err != nil {
		t.Fatal(err)
	}
	if updated.TotalAmount != 55 { // 60 - 5
		t.Fatalf("total após remover item = %.2f, esperado 55.00", updated.TotalAmount)
	}
}

func makeUnitVector768(axisA, axisB int, valA, valB float32) pgvector.Vector {
	vals := make([]float32, 768)
	vals[axisA] = valA
	vals[axisB] = valB
	return pgvector.NewVector(vals)
}

func TestIntegration_ProductMatchingAndSearchQueries(t *testing.T) {
	pool := newTestPool(t)
	ctx := context.Background()

	products := NewCanonicalProductRepository(pool)
	purchases := NewPurchaseRepository(pool)
	users := NewUserRepository(pool)
	stores := NewStoreRepository(pool)

	user := &domain.User{ID: uuid.New(), Name: "Busca " + uuid.NewString()[:6], Email: uuid.NewString() + "@teste.local"}
	if err := users.Create(ctx, user); err != nil {
		t.Fatal(err)
	}
	store, err := stores.FindOrCreateByName(ctx, "Mercado Busca "+uuid.NewString()[:6], "")
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	suffix := uuid.NewString()[:6]
	coffeeProd := &domain.CanonicalProduct{
		ID:        uuid.New(),
		Name:      "CAFÉ ESPECIAL " + suffix,
		Category:  "Bebidas",
		BaseUnit:  "kg",
		Embedding: makeUnitVector768(0, 1, 1.0, 0.0),
		CreatedAt: now,
		UpdatedAt: now,
	}
	beerProd := &domain.CanonicalProduct{
		ID:        uuid.New(),
		Name:      "CERVEJA ARTESANAL " + suffix,
		Category:  "Bebidas",
		BaseUnit:  "un",
		Embedding: makeUnitVector768(0, 1, 0.0, 1.0),
		CreatedAt: now,
		UpdatedAt: now,
	}
	if err := products.Create(ctx, coffeeProd); err != nil {
		t.Fatal(err)
	}
	if err := products.Create(ctx, beerProd); err != nil {
		t.Fatal(err)
	}

	// 1. FindByNormalizedName respeita base_unit e ignora acentos
	normCoffee := "cafe especial " + suffix
	found, err := products.FindByNormalizedName(ctx, normCoffee, "kg")
	if err != nil || found.ID != coffeeProd.ID {
		t.Fatalf("esperava achar café em kg, got=%v err=%v", found, err)
	}
	if _, err := products.FindByNormalizedName(ctx, normCoffee, "un"); err == nil {
		t.Fatalf("não deveria achar produto em kg quando consultado com base_unit=un")
	}

	// 2. FindNearestByEmbedding filtra por base_unit
	near, sim, err := products.FindNearestByEmbedding(ctx, makeUnitVector768(0, 1, 0.99, 0.14), "un", 0.80)
	if err == nil && near != nil && near.ID == coffeeProd.ID {
		t.Fatalf("não deveria retornar produto kg para consulta em un (sim=%.2f)", sim)
	}

	// 3. SearchSemantic aplica minSimilarity
	semHits, err := products.SearchSemantic(ctx, makeUnitVector768(0, 1, 0.0, 1.0), 0.90, 10)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range semHits {
		if h.ID == coffeeProd.ID {
			t.Fatalf("produto ortogonal (sim=0) não deveria passar do corte minSimilarity=0.90")
		}
	}

	// 4. Compra confirmada vs rascunho para SearchByName e GetPurchaseByID (CanonicalProductName)
	confirmedTag := "loteconfirmado" + suffix
	draftTag := "loterascunho" + suffix
	confirmedPurchase := &domain.Purchase{
		ID: uuid.New(), UserID: user.ID, StoreID: store.ID, PurchasedAt: now, CreatedAt: now, UpdatedAt: now,
		Status: domain.PurchaseStatusConfirmed, Origin: domain.PurchaseOriginManual, IsShared: true, TotalAmount: 30,
		Items: []domain.PurchaseItem{
			{RawDescription: "IPA " + confirmedTag, Quantity: 1, PackageSize: 1, PackageUnit: "un", TotalUnits: 1, TotalPrice: 30, UnitPrice: 30, NormalizedPrice: 30, CanonicalProductID: &beerProd.ID},
		},
	}
	draftPurchase := &domain.Purchase{
		ID: uuid.New(), UserID: user.ID, StoreID: store.ID, PurchasedAt: now, CreatedAt: now, UpdatedAt: now,
		Status: domain.PurchaseStatusDraft, Origin: domain.PurchaseOriginLLM, IsShared: true, TotalAmount: 20,
		Items: []domain.PurchaseItem{
			{RawDescription: "GRAO " + draftTag, Quantity: 1, PackageSize: 1, PackageUnit: "kg", TotalUnits: 1, TotalPrice: 20, UnitPrice: 20, NormalizedPrice: 20, CanonicalProductID: &coffeeProd.ID},
		},
	}
	if err := purchases.CreatePurchase(ctx, confirmedPurchase); err != nil {
		t.Fatal(err)
	}
	if err := purchases.CreatePurchase(ctx, draftPurchase); err != nil {
		t.Fatal(err)
	}

	// GetPurchaseByID retorna CanonicalProductName via LEFT JOIN
	loaded, err := purchases.GetPurchaseByID(ctx, confirmedPurchase.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(loaded.Items) != 1 || loaded.Items[0].CanonicalProductName != beerProd.Name {
		t.Fatalf("esperava CanonicalProductName=%q, obteve %+v", beerProd.Name, loaded.Items)
	}

	// SearchByName: sem acento, via raw_description confirmada, ignora rascunho e trata '%' literalmente
	if hits, err := products.SearchByName(ctx, "cafe especial "+suffix); err != nil || len(hits) != 1 || hits[0].ID != coffeeProd.ID {
		t.Fatalf("busca sem acento falhou: hits=%v err=%v", hits, err)
	}
	if hits, err := products.SearchByName(ctx, confirmedTag); err != nil || len(hits) != 1 || hits[0].ID != beerProd.ID {
		t.Fatalf("busca por raw_description confirmada falhou: hits=%v err=%v", hits, err)
	}
	if hits, err := products.SearchByName(ctx, draftTag); err != nil || len(hits) != 0 {
		t.Fatalf("raw_description de rascunho não deveria aparecer na busca: hits=%v err=%v", hits, err)
	}
	if hits, err := products.SearchByName(ctx, "%"); err != nil || len(hits) != 0 {
		t.Fatalf("curinga %% não deveria casar tudo: hits=%v err=%v", hits, err)
	}
}
