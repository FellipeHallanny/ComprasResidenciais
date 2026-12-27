package postgres

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

// newEmptyDatabasePool cria um banco vazio no mesmo servidor descartável, para simular
// o esquema anterior às migrações sem afetar os outros testes.
func newEmptyDatabasePool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	admin := newTestPool(t)
	name := "it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)") })

	cfg, err := pgxpool.ParseConfig(os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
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
	return pool
}

func TestIntegration_ResidentsBelongToLegacyHousehold(t *testing.T) {
	pool := newEmptyDatabasePool(t)
	ctx := context.Background()

	// Morador gravado antes de existir Casa.
	oldID := uuid.New()
	for _, q := range []string{
		`CREATE TABLE household_users (
			id UUID PRIMARY KEY,
			name VARCHAR(255) NOT NULL,
			email VARCHAR(255),
			is_blocked BOOLEAN NOT NULL DEFAULT FALSE,
			created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
			updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		)`,
		`INSERT INTO household_users (id, name) VALUES ('` + oldID.String() + `', 'Antigo')`,
	} {
		if _, err := pool.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunAutoMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}

	users := NewUserRepository(pool)
	now := time.Now()
	created := &domain.User{ID: uuid.New(), HouseholdID: domain.LegacyHouseholdID, Name: "Novo", Email: "novo@teste.local", CreatedAt: now, UpdatedAt: now}
	if err := users.Create(ctx, created); err != nil {
		t.Fatal(err)
	}

	for _, id := range []uuid.UUID{oldID, created.ID} {
		u, err := users.FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if u.HouseholdID != domain.LegacyHouseholdID {
			t.Fatalf("morador %s fora da casa legada: %s", u.Name, u.HouseholdID)
		}
	}
	all, err := users.ListAll(ctx, domain.LegacyHouseholdID)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range all {
		if u.HouseholdID != domain.LegacyHouseholdID {
			t.Fatalf("listagem sem a casa de %s", u.Name)
		}
	}

	residents, _, _, err := NewSettlementRepository(pool).GetCumulativeData(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, u := range residents {
		if u.HouseholdID != domain.LegacyHouseholdID {
			t.Fatalf("rateio sem a casa de %s", u.Name)
		}
	}

	// A verificação de e-mail não tem leitura na aplicação ainda (PR 5), então olha a coluna.
	snapshot := func() string {
		var s string
		if err := pool.QueryRow(ctx, `SELECT
			(SELECT string_agg(h::text, ';' ORDER BY id) FROM households h) || '|' ||
			(SELECT string_agg(concat_ws(',', id, household_id, email_verified_at), ';' ORDER BY id) FROM household_users)`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	var unverified, households int
	if err := pool.QueryRow(ctx, `SELECT (SELECT COUNT(*) FROM household_users WHERE email_verified_at IS NULL), (SELECT COUNT(*) FROM households)`).Scan(&unverified, &households); err != nil {
		t.Fatal(err)
	}
	if unverified != 0 || households != 1 {
		t.Fatalf("sem verificação: %d, casas: %d", unverified, households)
	}

	// Rodar de novo não altera nada nem verifica quem ficou sem verificação.
	if _, err := pool.Exec(ctx, `UPDATE household_users SET email_verified_at = NULL WHERE id = $1`, created.ID); err != nil {
		t.Fatal(err)
	}
	before := snapshot()
	if err := RunAutoMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(); after != before {
		t.Fatalf("segunda execução alterou os dados:\n%s\n%s", before, after)
	}
}

func TestIntegration_EmptyDatabaseGetsLegacyHousehold(t *testing.T) {
	pool := newEmptyDatabasePool(t)
	ctx := context.Background()
	if err := RunAutoMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM households WHERE id = $1`, domain.LegacyHouseholdID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("casas legadas: %d", n)
	}
}

func TestIntegration_OwnedDataBelongsToLegacyHousehold(t *testing.T) {
	pool := newEmptyDatabasePool(t)
	ctx := context.Background()
	migrate := func() {
		t.Helper()
		if err := RunAutoMigrations(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	tables := []string{"stores", "purchases", "pantry_items", "settlement_transfers"}

	// Volta ao esquema anterior à Casa para gravar dados "antigos" pelos repositórios atuais.
	migrate()
	for _, table := range tables {
		exec("ALTER TABLE " + table + " DROP COLUMN IF EXISTS household_id")
	}
	exec("ALTER TABLE stores DROP COLUMN IF EXISTS city, DROP COLUMN IF EXISTS uf")

	users := NewUserRepository(pool)
	stores := NewStoreRepository(pool)
	purchases := NewPurchaseRepository(pool)
	pantry := NewPantryRepository(pool)
	settlement := NewSettlementRepository(pool)

	now := time.Now().Truncate(time.Second)
	payer := &domain.User{ID: uuid.New(), HouseholdID: domain.LegacyHouseholdID, Name: "Ana", Email: "ana@teste.local", CreatedAt: now, UpdatedAt: now}
	other := &domain.User{ID: uuid.New(), HouseholdID: domain.LegacyHouseholdID, Name: "Bia", Email: "bia@teste.local", CreatedAt: now, UpdatedAt: now}
	for _, u := range []*domain.User{payer, other} {
		if err := users.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	// Um registro de cada tipo com dono, tudo pelos repositórios atuais.
	record := func(label string) {
		t.Helper()
		store, err := stores.FindOrCreateByName(ctx, "Mercado "+label, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := purchases.CreatePurchase(ctx, &domain.Purchase{
			ID: uuid.New(), UserID: payer.ID, StoreID: store.ID, PurchasedAt: now, CreatedAt: now, UpdatedAt: now,
			Status: domain.PurchaseStatusConfirmed, Origin: domain.PurchaseOriginManual, IsShared: true, TotalAmount: 40,
		}); err != nil {
			t.Fatal(err)
		}
		product := &domain.CanonicalProduct{ID: uuid.New(), Name: "Arroz " + label, Category: "Geral", BaseUnit: "kg",
			Embedding: makeUnitVector768(0, 1, 1, 0), CreatedAt: now, UpdatedAt: now}
		if err := NewCanonicalProductRepository(pool).Create(ctx, product); err != nil {
			t.Fatal(err)
		}
		// O repositório grava no esquema novo, então o item antigo entra por SQL.
		if label == "antigo" {
			exec(`INSERT INTO pantry_items (canonical_product_id) VALUES ($1)`, product.ID)
		} else if err := pantry.UpsertPantryItem(ctx, &domain.PantryItem{CanonicalProductID: product.ID, IsMonitored: true, Status: "IN_STOCK", AlertThresholdDays: 3}); err != nil {
			t.Fatal(err)
		}
		if err := settlement.CreateTransfer(ctx, &domain.SettlementTransfer{
			ID: uuid.New(), FromUserID: other.ID, ToUserID: payer.ID, Amount: 10, TransferredAt: now, PaymentMethod: "PIX", CreatedAt: now,
		}); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		residents, spending, transfers, err := settlement.GetCumulativeData(ctx)
		if err != nil {
			t.Fatal(err)
		}
		list, err := purchases.ListPurchases(ctx, 100, 0, "")
		if err != nil {
			t.Fatal(err)
		}
		items, err := pantry.ListAllViews(ctx)
		if err != nil {
			t.Fatal(err)
		}
		shops, err := stores.ListAll(ctx)
		if err != nil {
			t.Fatal(err)
		}
		b, err := json.Marshal([]any{residents, spending, transfers, list, items, shops})
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	allInLegacyHousehold := func(rows int) {
		t.Helper()
		for _, table := range tables {
			var total, legacy int
			if err := pool.QueryRow(ctx, "SELECT COUNT(*), COUNT(*) FILTER (WHERE household_id = $1) FROM "+table, domain.LegacyHouseholdID).Scan(&total, &legacy); err != nil {
				t.Fatal(err)
			}
			if total != rows || legacy != rows {
				t.Fatalf("%s: %d linhas, %d na casa legada, esperado %d", table, total, legacy, rows)
			}
		}
	}

	record("antigo")
	before := read()
	migrate()
	allInLegacyHousehold(1)
	if after := read(); after != before {
		t.Fatalf("migração mudou o que é devolvido:\n%s\n%s", before, after)
	}

	record("novo")
	allInLegacyHousehold(2)

	for _, table := range tables {
		for _, household := range []any{nil, uuid.New()} {
			if _, err := pool.Exec(ctx, "UPDATE "+table+" SET household_id = $1", household); err == nil {
				t.Fatalf("%s aceitou a casa %v", table, household)
			}
		}
	}
	exec("UPDATE stores SET city = NULL, uf = NULL")

	snapshot := func() string {
		t.Helper()
		var rows string
		if err := pool.QueryRow(ctx, `SELECT concat_ws('|',
			(SELECT string_agg(s::text, ';' ORDER BY id) FROM stores s),
			(SELECT string_agg(p::text, ';' ORDER BY id) FROM purchases p),
			(SELECT string_agg(i::text, ';' ORDER BY id) FROM pantry_items i),
			(SELECT string_agg(st::text, ';' ORDER BY id) FROM settlement_transfers st))`).Scan(&rows); err != nil {
			t.Fatal(err)
		}
		return rows
	}
	first := snapshot()
	migrate()
	if second := snapshot(); second != first {
		t.Fatalf("segunda execução alterou os dados:\n%s\n%s", first, second)
	}
}

func TestIntegration_PantryIsUniquePerHouseholdAndProduct(t *testing.T) {
	pool := newEmptyDatabasePool(t)
	ctx := context.Background()
	migrate := func() {
		t.Helper()
		if err := RunAutoMigrations(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	// Volta à unicidade só por produto, como está num banco já existente.
	migrate()
	exec(`DROP INDEX IF EXISTS pantry_items_household_product_idx`)
	exec(`ALTER TABLE pantry_items DROP CONSTRAINT IF EXISTS uq_pantry_canonical_product,
		ADD CONSTRAINT uq_pantry_canonical_product UNIQUE (canonical_product_id)`)
	migrate()
	migrate()

	products := NewCanonicalProductRepository(pool)
	newProduct := func(name string) uuid.UUID {
		t.Helper()
		now := time.Now()
		p := &domain.CanonicalProduct{ID: uuid.New(), Name: name, Category: "Geral", BaseUnit: "kg",
			Embedding: makeUnitVector768(0, 1, 1, 0), CreatedAt: now, UpdatedAt: now}
		if err := products.Create(ctx, p); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	otherHousehold := uuid.New()
	exec(`INSERT INTO households (id, name) VALUES ($1, 'Outra')`, otherHousehold)
	addToOther := func(product uuid.UUID) error {
		_, err := pool.Exec(ctx, `INSERT INTO pantry_items (household_id, canonical_product_id) VALUES ($1, $2)`, otherHousehold, product)
		return err
	}

	// Os três caminhos de gravação da despensa.
	pantry := NewPantryRepository(pool)
	saved, status, toggled := newProduct("Arroz"), newProduct("Feijão"), newProduct("Café")
	for range 2 {
		if err := pantry.UpsertPantryItem(ctx, &domain.PantryItem{CanonicalProductID: saved, IsMonitored: true, Status: "IN_STOCK", AlertThresholdDays: 3}); err != nil {
			t.Fatal(err)
		}
		if err := pantry.UpdateStatus(ctx, status, "OUT_OF_STOCK"); err != nil {
			t.Fatal(err)
		}
		if err := pantry.ToggleMonitored(ctx, toggled, true); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []uuid.UUID{saved, status, toggled} {
		if err := addToOther(id); err != nil {
			t.Fatalf("outra casa não pôde monitorar o mesmo produto: %v", err)
		}
		if err := addToOther(id); err == nil {
			t.Fatal("a mesma casa duplicou o produto")
		}
		var total int
		if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM pantry_items WHERE canonical_product_id = $1`, id).Scan(&total); err != nil {
			t.Fatal(err)
		}
		if total != 2 {
			t.Fatalf("itens do produto: %d, esperado 2", total)
		}
	}
}

func TestIntegration_FiscalKeyIsUniquePerHousehold(t *testing.T) {
	pool := newEmptyDatabasePool(t)
	ctx := context.Background()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := RunAutoMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}
	// Volta ao banco sem a unicidade, onde a mesma nota pôde entrar duas vezes.
	exec(`DROP INDEX IF EXISTS purchases_household_fiscal_key_idx`)

	store, err := NewStoreRepository(pool).FindOrCreateByName(ctx, "Mercado", "")
	if err != nil {
		t.Fatal(err)
	}
	purchases := NewPurchaseRepository(pool)
	create := func(key string) (uuid.UUID, error) {
		now := time.Now()
		p := &domain.Purchase{ID: uuid.New(), StoreID: store.ID, FiscalKey: key, PurchasedAt: now, CreatedAt: now, UpdatedAt: now,
			Status: domain.PurchaseStatusConfirmed, Origin: domain.PurchaseOriginManual}
		return p.ID, purchases.CreatePurchase(ctx, p)
	}
	const key = "23261200000000000000650010000000011000000018"
	first, err := create(key)
	if err != nil {
		t.Fatal(err)
	}
	second, err := create(key)
	if err != nil {
		t.Fatal(err)
	}

	err = RunAutoMigrations(ctx, pool)
	if err == nil {
		t.Fatal("migração aceitou chave fiscal duplicada")
	}
	for _, want := range []string{key, first.String(), second.String()} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("erro não diz %q: %v", want, err)
		}
	}
	if _, err := create(key); err != nil {
		t.Fatalf("a unicidade foi criada apesar das duplicatas: %v", err)
	}

	exec(`DELETE FROM purchases WHERE id <> $1`, first)
	for range 2 {
		if err := RunAutoMigrations(ctx, pool); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := create(key); err == nil {
		t.Fatal("a mesma casa gravou a chave duas vezes")
	}
	otherHousehold := uuid.New()
	exec(`INSERT INTO households (id, name) VALUES ($1, 'Outra')`, otherHousehold)
	exec(`INSERT INTO purchases (household_id, store_id, fiscal_key) VALUES ($1, $2, $3)`, otherHousehold, store.ID, key)

	for range 2 {
		if _, err := create(""); err != nil {
			t.Fatalf("compras sem chave conflitaram: %v", err)
		}
		exec(`INSERT INTO purchases (store_id, fiscal_key) VALUES ($1, NULL)`, store.ID)
	}
}
