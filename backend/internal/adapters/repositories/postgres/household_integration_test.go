package postgres

import (
	"context"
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
	created := &domain.User{ID: uuid.New(), Name: "Novo", Email: "novo@teste.local", CreatedAt: now, UpdatedAt: now}
	if err := users.Create(ctx, created); err != nil {
		t.Fatal(err)
	}

	for _, id := range []uuid.UUID{oldID, created.ID} {
		u, err := users.GetByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if u.HouseholdID != domain.LegacyHouseholdID {
			t.Fatalf("morador %s fora da casa legada: %s", u.Name, u.HouseholdID)
		}
	}
	all, err := users.ListAll(ctx)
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
