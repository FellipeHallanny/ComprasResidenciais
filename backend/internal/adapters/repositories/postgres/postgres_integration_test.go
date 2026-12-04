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
