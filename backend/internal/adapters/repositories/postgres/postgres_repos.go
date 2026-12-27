package postgres

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
)

type PostgresRepositories struct {
	pool *pgxpool.Pool
}

func NewPostgresRepositories(pool *pgxpool.Pool) *PostgresRepositories {
	return &PostgresRepositories{pool: pool}
}

// RegisterPgvectorType registra os codecs necessários para manipular pgvector no pgxpool
func RegisterPgvectorType(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	return pgxvec.RegisterTypes(ctx, conn.Conn())
}

// RunAutoMigrations aplica a criação do esquema completo e migrações caso o banco esteja vazio
func RunAutoMigrations(ctx context.Context, pool *pgxpool.Pool) error {
	migrations := []string{
		`CREATE EXTENSION IF NOT EXISTS vector;`,
		`CREATE EXTENSION IF NOT EXISTS "uuid-ossp";`,
		`CREATE TABLE IF NOT EXISTS household_users (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    name VARCHAR(255) NOT NULL,
		    email VARCHAR(255),
		    is_blocked BOOLEAN NOT NULL DEFAULT FALSE,
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS stores (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    name VARCHAR(255) NOT NULL,
		    cnpj VARCHAR(30),
		    address TEXT,
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS canonical_products (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    name VARCHAR(255) NOT NULL,
		    category VARCHAR(100) DEFAULT 'Geral',
		    base_unit VARCHAR(20) NOT NULL,
		    embedding vector(768),
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS canonical_products_embedding_hnsw_idx 
		ON canonical_products USING hnsw (embedding vector_cosine_ops);`,
		`CREATE INDEX IF NOT EXISTS canonical_products_name_lower_idx
		ON canonical_products (LOWER(TRIM(name)));`,
		`CREATE TABLE IF NOT EXISTS purchases (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    user_id UUID REFERENCES household_users(id) ON DELETE SET NULL,
		    store_id UUID NOT NULL REFERENCES stores(id) ON DELETE RESTRICT,
		    total_amount NUMERIC(12, 2) NOT NULL DEFAULT 0.00,
		    purchased_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
		    status VARCHAR(50) NOT NULL DEFAULT 'DRAFT',
		    origin VARCHAR(50) NOT NULL DEFAULT 'MANUAL',
		    fiscal_key VARCHAR(100),
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS purchases_purchased_at_idx ON purchases (purchased_at);`,
		`CREATE INDEX IF NOT EXISTS purchases_status_idx ON purchases (status);`,
		`CREATE INDEX IF NOT EXISTS purchases_status_purchased_at_idx ON purchases (status, purchased_at DESC);`,
		`CREATE TABLE IF NOT EXISTS purchase_items (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    purchase_id UUID NOT NULL REFERENCES purchases(id) ON DELETE CASCADE,
		    raw_description VARCHAR(255) NOT NULL,
		    quantity NUMERIC(10, 3) NOT NULL DEFAULT 1.0,
		    package_size NUMERIC(10, 3) NOT NULL DEFAULT 1.0,
		    package_unit VARCHAR(20) NOT NULL,
		    total_units NUMERIC(10, 3) NOT NULL,
		    total_price NUMERIC(12, 2) NOT NULL,
		    unit_price NUMERIC(12, 2) NOT NULL,
		    normalized_price NUMERIC(12, 4) NOT NULL,
		    canonical_product_id UUID REFERENCES canonical_products(id) ON DELETE SET NULL,
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS purchase_items_canonical_idx ON purchase_items (canonical_product_id);`,
		`CREATE INDEX IF NOT EXISTS purchase_items_purchase_id_idx ON purchase_items (purchase_id);`,
		`CREATE INDEX IF NOT EXISTS purchase_items_can_norm_price_idx ON purchase_items (canonical_product_id, normalized_price ASC);`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS is_blocked BOOLEAN NOT NULL DEFAULT FALSE;`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS password_hash VARCHAR(255) NOT NULL DEFAULT '';`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS role VARCHAR(20) NOT NULL DEFAULT 'MEMBER';`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS phone VARCHAR(50) NOT NULL DEFAULT '';`,
		`CREATE UNIQUE INDEX IF NOT EXISTS household_users_email_idx ON household_users (email) WHERE email IS NOT NULL AND email <> '';`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS telegram_chat_id BIGINT;`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS telegram_username VARCHAR(100) NOT NULL DEFAULT '';`,
		`CREATE UNIQUE INDEX IF NOT EXISTS household_users_telegram_chat_id_idx ON household_users (telegram_chat_id) WHERE telegram_chat_id IS NOT NULL;`,
		`CREATE TABLE IF NOT EXISTS telegram_link_tokens (
		    token VARCHAR(10) PRIMARY KEY,
		    user_id UUID NOT NULL REFERENCES household_users(id) ON DELETE CASCADE,
		    expires_at TIMESTAMP WITH TIME ZONE NOT NULL,
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE TABLE IF NOT EXISTS pantry_items (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    canonical_product_id UUID NOT NULL REFERENCES canonical_products(id) ON DELETE CASCADE,
		    is_monitored BOOLEAN NOT NULL DEFAULT true,
		    status VARCHAR(20) NOT NULL DEFAULT 'IN_STOCK',
		    avg_cycle_days NUMERIC(8, 2) DEFAULT NULL,
		    daily_consumption_rate NUMERIC(10, 4) DEFAULT NULL,
		    last_purchased_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
		    last_purchase_quantity NUMERIC(10, 3) DEFAULT NULL,
		    predicted_depletion_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
		    alert_threshold_days INT NOT NULL DEFAULT 3,
		    last_alerted_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
		    manual_override_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
		    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS idx_pantry_status ON pantry_items (status);`,
		`CREATE INDEX IF NOT EXISTS idx_pantry_predicted_depletion ON pantry_items (predicted_depletion_at) WHERE is_monitored = true;`,
		`ALTER TABLE purchase_items ADD COLUMN IF NOT EXISTS discount NUMERIC(12, 2) NOT NULL DEFAULT 0.00;`,
		`ALTER TABLE purchases ADD COLUMN IF NOT EXISTS discount NUMERIC(12, 2) NOT NULL DEFAULT 0.00;`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS pix_key VARCHAR(255) NOT NULL DEFAULT '';`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS pix_key_type VARCHAR(20) NOT NULL DEFAULT 'CPF';`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS pix_city VARCHAR(100) NOT NULL DEFAULT 'SAO PAULO';`,
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS split_weight NUMERIC(5, 2) NOT NULL DEFAULT 1.00;`,
		`ALTER TABLE purchases ADD COLUMN IF NOT EXISTS is_shared BOOLEAN NOT NULL DEFAULT TRUE;`,
		`CREATE INDEX IF NOT EXISTS idx_purchases_is_shared ON purchases (is_shared);`,
		`CREATE TABLE IF NOT EXISTS settlement_transfers (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    from_user_id UUID NOT NULL REFERENCES household_users(id) ON DELETE RESTRICT,
		    to_user_id UUID NOT NULL REFERENCES household_users(id) ON DELETE RESTRICT,
		    amount NUMERIC(12, 2) NOT NULL CHECK (amount > 0),
		    transferred_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
		    payment_method VARCHAR(30) NOT NULL DEFAULT 'PIX',
		    tx_id VARCHAR(100) NOT NULL DEFAULT '',
		    notes TEXT NOT NULL DEFAULT '',
		    created_by_user_id UUID REFERENCES household_users(id) ON DELETE SET NULL,
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`CREATE INDEX IF NOT EXISTS idx_settlement_transfers_from_user ON settlement_transfers (from_user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_settlement_transfers_to_user ON settlement_transfers (to_user_id);`,
		`CREATE INDEX IF NOT EXISTS idx_settlement_transfers_transferred_at ON settlement_transfers (transferred_at DESC);`,
		`CREATE TABLE IF NOT EXISTS households (
		    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
		    name VARCHAR(255) NOT NULL,
		    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
		);`,
		`INSERT INTO households (id, name) VALUES ('` + domain.LegacyHouseholdID.String() + `', 'Casa') ON CONFLICT (id) DO NOTHING;`,
		// O DEFAULT preenche os moradores atuais e cobre inserções que ainda não informam a casa (sai no PR 2).
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS household_id UUID NOT NULL DEFAULT '` + domain.LegacyHouseholdID.String() + `' REFERENCES households(id);`,
		// DEFAULT em vez de UPDATE: um UPDATE a cada subida verificaria quem ainda não verificou (sai no PR 5).
		`ALTER TABLE household_users ADD COLUMN IF NOT EXISTS email_verified_at TIMESTAMP WITH TIME ZONE DEFAULT now();`,
	}
	// Mesmo DEFAULT temporário dos moradores (sai no PR 2). Itens de compra herdam a casa pela compra.
	for _, table := range []string{"stores", "purchases", "pantry_items", "settlement_transfers"} {
		migrations = append(migrations, `ALTER TABLE `+table+` ADD COLUMN IF NOT EXISTS household_id UUID NOT NULL DEFAULT '`+domain.LegacyHouseholdID.String()+`' REFERENCES households(id);`)
	}
	// A despensa é única por casa e produto; o índice também serve de índice por casa.
	migrations = append(migrations,
		`ALTER TABLE stores ADD COLUMN IF NOT EXISTS city VARCHAR(100), ADD COLUMN IF NOT EXISTS uf VARCHAR(2);`,
		`CREATE INDEX IF NOT EXISTS stores_household_name_idx ON stores (household_id, LOWER(name));`,
		`CREATE INDEX IF NOT EXISTS purchases_household_purchased_at_idx ON purchases (household_id, purchased_at DESC);`,
		`CREATE INDEX IF NOT EXISTS settlement_transfers_household_transferred_at_idx ON settlement_transfers (household_id, transferred_at DESC);`,
		`CREATE UNIQUE INDEX IF NOT EXISTS pantry_items_household_product_idx ON pantry_items (household_id, canonical_product_id);`,
		`ALTER TABLE pantry_items DROP CONSTRAINT IF EXISTS uq_pantry_canonical_product;`,
	)

	for _, m := range migrations {
		if _, err := pool.Exec(ctx, m); err != nil {
			log.Printf("Warning: error running migration statement: %v", err)
			return err
		}
	}

	// Saneamento idempotente de registros legados gravados exatamente em 00:00:00 UTC
	// (convertidos para meio-dia na timezone de negócio, evitando exclusão no dia 01 do mês).
	appTZ := domain.AppTimezoneName()
	legacyDateFixQueries := []string{
		`UPDATE purchases
		 SET purchased_at = ((purchased_at AT TIME ZONE 'UTC')::date + TIME '12:00:00') AT TIME ZONE $1
		 WHERE EXTRACT(HOUR FROM purchased_at AT TIME ZONE 'UTC') = 0
		   AND EXTRACT(MINUTE FROM purchased_at AT TIME ZONE 'UTC') = 0
		   AND EXTRACT(SECOND FROM purchased_at AT TIME ZONE 'UTC') = 0;`,
		`UPDATE pantry_items
		 SET last_purchased_at = ((last_purchased_at AT TIME ZONE 'UTC')::date + TIME '12:00:00') AT TIME ZONE $1
		 WHERE last_purchased_at IS NOT NULL
		   AND EXTRACT(HOUR FROM last_purchased_at AT TIME ZONE 'UTC') = 0
		   AND EXTRACT(MINUTE FROM last_purchased_at AT TIME ZONE 'UTC') = 0
		   AND EXTRACT(SECOND FROM last_purchased_at AT TIME ZONE 'UTC') = 0;`,
	}
	for _, q := range legacyDateFixQueries {
		if _, err := pool.Exec(ctx, q, appTZ); err != nil {
			log.Printf("Warning: error normalizing legacy UTC midnight timestamps: %v", err)
			return err
		}
	}
	// Por último: se houver duplicatas, o resto das migrações já rodou.
	return createFiscalKeyIndex(ctx, pool)
}

// createFiscalKeyIndex impede a mesma nota duas vezes na casa. Confere antes para o erro dizer quais compras corrigir.
func createFiscalKeyIndex(ctx context.Context, pool *pgxpool.Pool) error {
	var duplicates string
	if err := pool.QueryRow(ctx, `SELECT COALESCE(string_agg(d, '; '), '') FROM (
		SELECT fiscal_key || ' (compras ' || string_agg(id::text, ', ') || ')' AS d
		FROM purchases WHERE fiscal_key <> ''
		GROUP BY household_id, fiscal_key HAVING COUNT(*) > 1) x`).Scan(&duplicates); err != nil {
		return err
	}
	if duplicates != "" {
		return fmt.Errorf("chaves fiscais duplicadas na mesma casa, a unicidade não foi criada; apague as repetidas e reinicie: %s", duplicates)
	}
	_, err := pool.Exec(ctx, `CREATE UNIQUE INDEX IF NOT EXISTS purchases_household_fiscal_key_idx ON purchases (household_id, fiscal_key) WHERE fiscal_key <> ''`)
	return err
}

// --- UserRepository Implementation ---

type userRepo struct {
	pool *pgxpool.Pool
}

func NewUserRepository(pool *pgxpool.Pool) ports.UserRepository {
	return &userRepo{pool: pool}
}

func scanUserRow(row pgx.Row) (*domain.User, error) {
	var u domain.User
	var tgChatID *int64
	var tgUsername string
	err := row.Scan(
		&u.ID, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.Role, &u.IsBlocked,
		&tgChatID, &tgUsername, &u.PixKey, &u.PixKeyType, &u.PixCity, &u.SplitWeight,
		&u.CreatedAt, &u.UpdatedAt, &u.HouseholdID,
	)
	if err != nil {
		return nil, err
	}
	u.TelegramChatID = tgChatID
	u.TelegramUsername = tgUsername
	if u.SplitWeight <= 0 {
		u.SplitWeight = 1.0
	}
	return &u, nil
}

func (r *userRepo) Create(ctx context.Context, u *domain.User) error {
	if u.Role == "" {
		u.Role = domain.UserRoleMember
	}
	if u.SplitWeight <= 0 {
		u.SplitWeight = 1.0
	}
	if u.PixKeyType == "" {
		u.PixKeyType = "CPF"
	}
	if u.PixCity == "" {
		u.PixCity = "SAO PAULO"
	}
	query := `INSERT INTO household_users (id, name, email, phone, password_hash, role, is_blocked, telegram_chat_id, telegram_username, pix_key, pix_key_type, pix_city, split_weight, created_at, updated_at, household_id) 
	          VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16)`
	_, err := r.pool.Exec(ctx, query, u.ID, u.Name, u.Email, u.Phone, u.PasswordHash, u.Role, u.IsBlocked, u.TelegramChatID, u.TelegramUsername, u.PixKey, u.PixKeyType, u.PixCity, u.SplitWeight, u.CreatedAt, u.UpdatedAt, u.HouseholdID)
	return err
}

func (r *userRepo) GetByID(ctx context.Context, householdID, id uuid.UUID) (*domain.User, error) {
	u, err := r.FindByID(ctx, id)
	if err != nil {
		return nil, err
	}
	if u.HouseholdID != householdID {
		return nil, pgx.ErrNoRows
	}
	return u, nil
}

func (r *userRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error) {
	query := `SELECT id, name, COALESCE(email, ''), COALESCE(phone, ''), COALESCE(password_hash, ''), COALESCE(role, 'MEMBER'), is_blocked, telegram_chat_id, COALESCE(telegram_username, ''), COALESCE(pix_key, ''), COALESCE(pix_key_type, 'CPF'), COALESCE(pix_city, 'SAO PAULO'), COALESCE(split_weight, 1.00), created_at, updated_at, household_id FROM household_users WHERE id = $1`
	return scanUserRow(r.pool.QueryRow(ctx, query, id))
}

func (r *userRepo) GetByEmail(ctx context.Context, email string) (*domain.User, error) {
	query := `SELECT id, name, COALESCE(email, ''), COALESCE(phone, ''), COALESCE(password_hash, ''), COALESCE(role, 'MEMBER'), is_blocked, telegram_chat_id, COALESCE(telegram_username, ''), COALESCE(pix_key, ''), COALESCE(pix_key_type, 'CPF'), COALESCE(pix_city, 'SAO PAULO'), COALESCE(split_weight, 1.00), created_at, updated_at, household_id FROM household_users WHERE LOWER(email) = LOWER($1)`
	return scanUserRow(r.pool.QueryRow(ctx, query, email))
}

func (r *userRepo) FindByTelegramChatID(ctx context.Context, chatID int64) (*domain.User, error) {
	query := `SELECT id, name, COALESCE(email, ''), COALESCE(phone, ''), COALESCE(password_hash, ''), COALESCE(role, 'MEMBER'), is_blocked, telegram_chat_id, COALESCE(telegram_username, ''), COALESCE(pix_key, ''), COALESCE(pix_key_type, 'CPF'), COALESCE(pix_city, 'SAO PAULO'), COALESCE(split_weight, 1.00), created_at, updated_at, household_id FROM household_users WHERE telegram_chat_id = $1`
	u, err := scanUserRow(r.pool.QueryRow(ctx, query, chatID))
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.ErrUserNotFound
		}
		return nil, err
	}
	return u, nil
}

func (r *userRepo) LinkTelegramChatID(ctx context.Context, userID uuid.UUID, chatID int64, username string) error {
	query := `UPDATE household_users SET telegram_chat_id = $2, telegram_username = $3, updated_at = $4 WHERE id = $1`
	res, err := r.pool.Exec(ctx, query, userID, chatID, username, time.Now())
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

func (r *userRepo) UnlinkTelegramChatID(ctx context.Context, householdID, userID uuid.UUID) error {
	query := `UPDATE household_users SET telegram_chat_id = NULL, telegram_username = '', updated_at = $2 WHERE id = $1 AND household_id = $3`
	res, err := r.pool.Exec(ctx, query, userID, time.Now(), householdID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return domain.ErrUserNotFound
	}
	return nil
}

func (r *userRepo) CreateTelegramLinkToken(ctx context.Context, userID uuid.UUID) (string, error) {
	_, _ = r.pool.Exec(ctx, `DELETE FROM telegram_link_tokens WHERE user_id = $1 OR expires_at < $2`, userID, time.Now())

	// 8 caracteres base32 (~10^12 combinações): inviável adivinhar pelo bot nos 15 min de validade
	token := rand.Text()[:8]

	expiresAt := time.Now().Add(15 * time.Minute)
	query := `INSERT INTO telegram_link_tokens (token, user_id, expires_at) VALUES ($1, $2, $3)`
	if _, err := r.pool.Exec(ctx, query, token, userID, expiresAt); err != nil {
		return "", err
	}
	return token, nil
}

func (r *userRepo) ValidateTelegramLinkToken(ctx context.Context, token string) (*domain.User, error) {
	query := `SELECT user_id FROM telegram_link_tokens WHERE token = $1 AND expires_at > $2`
	var userID uuid.UUID
	token = strings.ToUpper(strings.TrimSpace(token)) // aceita o código digitado em minúsculas
	err := r.pool.QueryRow(ctx, query, token, time.Now()).Scan(&userID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, errors.New("código de vinculação inválido ou expirado")
		}
		return nil, err
	}

	_, _ = r.pool.Exec(ctx, `DELETE FROM telegram_link_tokens WHERE token = $1`, token)
	return r.FindByID(ctx, userID)
}

func (r *userRepo) ListAll(ctx context.Context, householdID uuid.UUID) ([]domain.User, error) {
	query := `SELECT id, name, COALESCE(email, ''), COALESCE(phone, ''), COALESCE(password_hash, ''), COALESCE(role, 'MEMBER'), is_blocked, telegram_chat_id, COALESCE(telegram_username, ''), COALESCE(pix_key, ''), COALESCE(pix_key_type, 'CPF'), COALESCE(pix_city, 'SAO PAULO'), COALESCE(split_weight, 1.00), created_at, updated_at, household_id FROM household_users WHERE household_id = $1 ORDER BY name ASC`
	rows, err := r.pool.Query(ctx, query, householdID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	users := make([]domain.User, 0, 8)
	for rows.Next() {
		var u domain.User
		var tgChatID *int64
		var tgUsername string
		if err := rows.Scan(
			&u.ID, &u.Name, &u.Email, &u.Phone, &u.PasswordHash, &u.Role, &u.IsBlocked,
			&tgChatID, &tgUsername, &u.PixKey, &u.PixKeyType, &u.PixCity, &u.SplitWeight,
			&u.CreatedAt, &u.UpdatedAt, &u.HouseholdID,
		); err != nil {
			return nil, err
		}
		u.TelegramChatID = tgChatID
		u.TelegramUsername = tgUsername
		if u.SplitWeight <= 0 {
			u.SplitWeight = 1.0
		}
		users = append(users, u)
	}
	return users, nil
}

func (r *userRepo) Update(ctx context.Context, u *domain.User) error {
	if u.Role == "" {
		u.Role = domain.UserRoleMember
	}
	if u.SplitWeight <= 0 {
		u.SplitWeight = 1.0
	}
	if u.PixKeyType == "" {
		u.PixKeyType = "CPF"
	}
	if u.PixCity == "" {
		u.PixCity = "SAO PAULO"
	}
	query := `UPDATE household_users SET name = $2, email = $3, phone = $4, password_hash = $5, role = $6, is_blocked = $7, telegram_chat_id = $8, telegram_username = $9, pix_key = $10, pix_key_type = $11, pix_city = $12, split_weight = $13, updated_at = $14 WHERE id = $1 AND household_id = $15`
	res, err := r.pool.Exec(ctx, query, u.ID, u.Name, u.Email, u.Phone, u.PasswordHash, u.Role, u.IsBlocked, u.TelegramChatID, u.TelegramUsername, u.PixKey, u.PixKeyType, u.PixCity, u.SplitWeight, time.Now(), u.HouseholdID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *userRepo) Delete(ctx context.Context, householdID, id uuid.UUID) error {
	query := `DELETE FROM household_users WHERE id = $1 AND household_id = $2`
	res, err := r.pool.Exec(ctx, query, id, householdID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *userRepo) Block(ctx context.Context, householdID, id uuid.UUID) error {
	query := `UPDATE household_users SET is_blocked = TRUE, updated_at = $2 WHERE id = $1 AND household_id = $3`
	res, err := r.pool.Exec(ctx, query, id, time.Now(), householdID)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *userRepo) Count(ctx context.Context) (int64, error) {
	query := `SELECT COUNT(*) FROM household_users`
	var count int64
	err := r.pool.QueryRow(ctx, query).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (r *userRepo) CountPurchasesByUserID(ctx context.Context, id uuid.UUID) (int64, error) {
	query := `SELECT COUNT(*) FROM purchases WHERE user_id = $1`
	var count int64
	err := r.pool.QueryRow(ctx, query, id).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (r *userRepo) CountAdmins(ctx context.Context, householdID uuid.UUID) (int64, error) {
	query := `SELECT COUNT(*) FROM household_users WHERE role = 'ADMIN' AND password_hash <> '' AND is_blocked = FALSE AND household_id = $1`
	var count int64
	err := r.pool.QueryRow(ctx, query, householdID).Scan(&count)
	if err != nil {
		return 0, err
	}
	return count, nil
}

// --- StoreRepository Implementation ---

type storeRepo struct {
	pool *pgxpool.Pool
}

func NewStoreRepository(pool *pgxpool.Pool) ports.StoreRepository {
	return &storeRepo{pool: pool}
}

func (r *storeRepo) FindOrCreateByName(ctx context.Context, name string, cnpj string) (*domain.Store, error) {
	// CNPJ (só dígitos) identifica a loja melhor que o nome, que a IA escreve de jeitos diferentes; o nome fica como reserva
	query := `SELECT id, name, COALESCE(cnpj, ''), COALESCE(address, ''), created_at, updated_at FROM stores
		WHERE (regexp_replace($2, '\D', '', 'g') <> '' AND regexp_replace(COALESCE(cnpj, ''), '\D', '', 'g') = regexp_replace($2, '\D', '', 'g'))
		   OR LOWER(name) = LOWER($1)
		ORDER BY (regexp_replace(COALESCE(cnpj, ''), '\D', '', 'g') = regexp_replace($2, '\D', '', 'g')) DESC
		LIMIT 1`
	var s domain.Store
	err := r.pool.QueryRow(ctx, query, name, cnpj).Scan(&s.ID, &s.Name, &s.CNPJ, &s.Address, &s.CreatedAt, &s.UpdatedAt)
	if err == nil {
		return &s, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}

	// Criar novo
	s = domain.Store{
		ID:        uuid.New(),
		Name:      name,
		CNPJ:      cnpj,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}
	insertQuery := `INSERT INTO stores (id, name, cnpj, address, created_at, updated_at) VALUES ($1, $2, $3, $4, $5, $6)`
	_, err = r.pool.Exec(ctx, insertQuery, s.ID, s.Name, s.CNPJ, s.Address, s.CreatedAt, s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *storeRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.Store, error) {
	query := `SELECT id, name, COALESCE(cnpj, ''), COALESCE(address, ''), created_at, updated_at FROM stores WHERE id = $1`
	var s domain.Store
	err := r.pool.QueryRow(ctx, query, id).Scan(&s.ID, &s.Name, &s.CNPJ, &s.Address, &s.CreatedAt, &s.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *storeRepo) ListAll(ctx context.Context) ([]domain.Store, error) {
	query := `SELECT id, name, COALESCE(cnpj, ''), COALESCE(address, ''), created_at, updated_at FROM stores ORDER BY name ASC`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	stores := make([]domain.Store, 0, 16)
	for rows.Next() {
		var s domain.Store
		if err := rows.Scan(&s.ID, &s.Name, &s.CNPJ, &s.Address, &s.CreatedAt, &s.UpdatedAt); err != nil {
			return nil, err
		}
		stores = append(stores, s)
	}
	return stores, nil
}

func (r *storeRepo) Update(ctx context.Context, s *domain.Store) error {
	query := `UPDATE stores SET name = $2, cnpj = $3, address = $4, updated_at = $5 WHERE id = $1`
	res, err := r.pool.Exec(ctx, query, s.ID, s.Name, s.CNPJ, s.Address, time.Now())
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *storeRepo) Delete(ctx context.Context, id uuid.UUID) error {
	query := `DELETE FROM stores WHERE id = $1`
	res, err := r.pool.Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// --- CanonicalProductRepository Implementation ---

type productRepo struct {
	pool *pgxpool.Pool
}

func NewCanonicalProductRepository(pool *pgxpool.Pool) ports.CanonicalProductRepository {
	return &productRepo{pool: pool}
}

func (r *productRepo) Create(ctx context.Context, p *domain.CanonicalProduct) error {
	query := `INSERT INTO canonical_products (id, name, category, base_unit, embedding, created_at, updated_at)
	          VALUES ($1, $2, $3, $4, $5, $6, $7)`
	_, err := r.pool.Exec(ctx, query, p.ID, p.Name, p.Category, p.BaseUnit, p.Embedding, p.CreatedAt, p.UpdatedAt)
	return err
}

func (r *productRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.CanonicalProduct, error) {
	query := `SELECT id, name, COALESCE(category, 'Geral'), base_unit, embedding, created_at, updated_at FROM canonical_products WHERE id = $1`
	var p domain.CanonicalProduct
	err := r.pool.QueryRow(ctx, query, id).Scan(&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.Embedding, &p.CreatedAt, &p.UpdatedAt)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *productRepo) FindNearestByEmbedding(ctx context.Context, vec pgvector.Vector, baseUnit string, minSimilarity float32) (*domain.CanonicalProduct, float32, error) {
	trimmedUnit := strings.TrimSpace(baseUnit)
	query := `
		SELECT id, name, COALESCE(category, 'Geral'), base_unit, created_at, updated_at,
		       1 - (embedding <=> $1) AS similarity
		FROM canonical_products
		WHERE embedding IS NOT NULL
		  AND ($2 = '' OR LOWER(base_unit) = LOWER($2))
		ORDER BY embedding <=> $1 ASC
		LIMIT 1
	`
	var p domain.CanonicalProduct
	var similarity float32
	var err error

	if trimmedUnit != "" {
		// Com filtro de base_unit, o HNSW padrão (ef_search=40) pode esgotar os vizinhos
		// antes de encontrar o mais próximo na mesma unidade; iterative_scan continua buscando.
		tx, txErr := r.pool.BeginTx(ctx, pgx.TxOptions{AccessMode: pgx.ReadOnly})
		if txErr != nil {
			return nil, 0, txErr
		}
		defer func() { _ = tx.Rollback(ctx) }()

		if _, setErr := tx.Exec(ctx, `SET LOCAL hnsw.iterative_scan = strict_order`); setErr != nil {
			// Fallback seguro caso o banco rode pgvector < 0.8 sem iterative_scan
			_ = tx.Rollback(ctx)
			err = r.pool.QueryRow(ctx, query, vec, trimmedUnit).Scan(
				&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.CreatedAt, &p.UpdatedAt, &similarity,
			)
		} else {
			err = tx.QueryRow(ctx, query, vec, trimmedUnit).Scan(
				&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.CreatedAt, &p.UpdatedAt, &similarity,
			)
		}
	} else {
		err = r.pool.QueryRow(ctx, query, vec, trimmedUnit).Scan(
			&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.CreatedAt, &p.UpdatedAt, &similarity,
		)
	}
	if err != nil {
		return nil, 0, err
	}
	if similarity < minSimilarity {
		return nil, similarity, pgx.ErrNoRows
	}
	return &p, similarity, nil
}

const (
	sqlAccentFrom = "ÁÀÂÃÄáàâãäÉÈÊËéèêëÍÌÎÏíìîïÓÒÔÕÖóòôõöÚÙÛÜúùûüÇç"
	sqlAccentTo   = "AAAAAaaaaaEEEEeeeeIIIIiiiiOOOOOoooooUUUUuuuuCc"
)

func (r *productRepo) FindByNormalizedName(ctx context.Context, normalizedName, baseUnit string) (*domain.CanonicalProduct, error) {
	normalizedName = strings.TrimSpace(normalizedName)
	if normalizedName == "" {
		return nil, pgx.ErrNoRows
	}
	query := fmt.Sprintf(`
		SELECT id, name, COALESCE(category, 'Geral'), base_unit, created_at, updated_at
		FROM canonical_products
		WHERE LOWER(TRIM(regexp_replace(
			translate(name, '%s', '%s'),
			'[^a-zA-Z0-9]+', ' ', 'g'
		))) = $1
		  AND ($2 = '' OR LOWER(base_unit) = LOWER($2))
		ORDER BY created_at ASC
		LIMIT 1
	`, sqlAccentFrom, sqlAccentTo)
	var p domain.CanonicalProduct
	err := r.pool.QueryRow(ctx, query, normalizedName, strings.TrimSpace(baseUnit)).Scan(
		&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &p, nil
}

func (r *productRepo) SearchSemantic(ctx context.Context, vec pgvector.Vector, minSimilarity float32, limit int) ([]domain.CanonicalProduct, error) {
	if limit <= 0 {
		limit = 10
	}
	query := `
		SELECT id, name, COALESCE(category, 'Geral'), base_unit, created_at, updated_at,
		       1 - (embedding <=> $1) AS similarity
		FROM canonical_products
		WHERE embedding IS NOT NULL
		ORDER BY embedding <=> $1 ASC
		LIMIT $2
	`
	rows, err := r.pool.Query(ctx, query, vec, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	prods := make([]domain.CanonicalProduct, 0, limit)
	for rows.Next() {
		var p domain.CanonicalProduct
		var similarity float32
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.CreatedAt, &p.UpdatedAt, &similarity); err != nil {
			return nil, err
		}
		if minSimilarity > 0 && similarity < minSimilarity {
			continue
		}
		prods = append(prods, p)
	}
	return prods, nil
}

func (r *productRepo) SearchByName(ctx context.Context, queryStr string) ([]domain.CanonicalProduct, error) {
	query := fmt.Sprintf(`
		WITH norm AS (
			SELECT LOWER(TRIM(translate($1, '%[1]s', '%[2]s'))) AS q
		)
		SELECT cp.id, cp.name, COALESCE(cp.category, 'Geral'), cp.base_unit, cp.created_at, cp.updated_at
		FROM canonical_products cp, norm
		WHERE norm.q <> '' AND (
			strpos(LOWER(translate(cp.name, '%[1]s', '%[2]s')), norm.q) > 0
			OR strpos(LOWER(translate(COALESCE(cp.category, ''), '%[1]s', '%[2]s')), norm.q) > 0
			OR EXISTS (
				SELECT 1
				FROM purchase_items pi
				JOIN purchases p ON p.id = pi.purchase_id
				WHERE pi.canonical_product_id = cp.id
				  AND p.status = 'CONFIRMED'
				  AND strpos(LOWER(translate(pi.raw_description, '%[1]s', '%[2]s')), norm.q) > 0
			)
		)
		ORDER BY
			CASE
				WHEN starts_with(LOWER(translate(cp.name, '%[1]s', '%[2]s')), norm.q) THEN 0
				WHEN strpos(LOWER(translate(cp.name, '%[1]s', '%[2]s')), norm.q) > 0 THEN 1
				ELSE 2
			END ASC,
			cp.name ASC
		LIMIT 20
	`, sqlAccentFrom, sqlAccentTo)
	rows, err := r.pool.Query(ctx, query, queryStr)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	prods := make([]domain.CanonicalProduct, 0, 20)
	for rows.Next() {
		var p domain.CanonicalProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		prods = append(prods, p)
	}
	return prods, nil
}

func (r *productRepo) ListAll(ctx context.Context) ([]domain.CanonicalProduct, error) {
	query := `SELECT id, name, COALESCE(category, 'Geral'), base_unit, created_at, updated_at FROM canonical_products ORDER BY name ASC`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	prods := make([]domain.CanonicalProduct, 0, 32)
	for rows.Next() {
		var p domain.CanonicalProduct
		if err := rows.Scan(&p.ID, &p.Name, &p.Category, &p.BaseUnit, &p.CreatedAt, &p.UpdatedAt); err != nil {
			return nil, err
		}
		prods = append(prods, p)
	}
	return prods, nil
}

// --- PurchaseRepository Implementation ---

type purchaseRepo struct {
	pool *pgxpool.Pool
}

func NewPurchaseRepository(pool *pgxpool.Pool) ports.PurchaseRepository {
	return &purchaseRepo{pool: pool}
}

// CreatePurchase persiste o registro mestre da compra e realiza inserção em lote (batch copy)
// de todos os itens usando o protocolo binário tx.CopyFrom, reduzindo de 50 round-trips para 1.
func (r *purchaseRepo) CreatePurchase(ctx context.Context, p *domain.Purchase) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	purchaseQuery := `
		INSERT INTO purchases (id, user_id, store_id, total_amount, purchased_at, status, origin, fiscal_key, is_shared, discount, created_at, updated_at)
		VALUES ($1, NULLIF($2, '00000000-0000-0000-0000-000000000000'::uuid), $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
	`
	_, err = tx.Exec(ctx, purchaseQuery,
		p.ID, p.UserID, p.StoreID, p.TotalAmount, p.PurchasedAt, p.Status, p.Origin, p.FiscalKey, p.IsShared, p.Discount, p.CreatedAt, p.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("failed to insert purchase: %w", err)
	}

	if len(p.Items) > 0 {
		rows := make([][]any, len(p.Items))
		for i := range p.Items {
			item := &p.Items[i]
			itemUUID := item.ID
			if itemUUID == uuid.Nil {
				itemUUID = uuid.New()
				item.ID = itemUUID
			}
			itemCreatedAt := item.CreatedAt
			if itemCreatedAt.IsZero() {
				itemCreatedAt = time.Now()
				item.CreatedAt = itemCreatedAt
			}
			rows[i] = []any{
				itemUUID, p.ID, item.RawDescription, item.Quantity, item.PackageSize, item.PackageUnit,
				item.TotalUnits, item.TotalPrice, item.UnitPrice, item.NormalizedPrice, item.Discount, item.CanonicalProductID, itemCreatedAt,
			}
		}

		_, err = tx.CopyFrom(
			ctx,
			pgx.Identifier{"purchase_items"},
			[]string{
				"id", "purchase_id", "raw_description", "quantity", "package_size", "package_unit",
				"total_units", "total_price", "unit_price", "normalized_price", "discount", "canonical_product_id", "created_at",
			},
			pgx.CopyFromRows(rows),
		)
		if err != nil {
			return fmt.Errorf("failed to batch insert purchase items via CopyFrom: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (r *purchaseRepo) UpdatePurchase(ctx context.Context, p *domain.Purchase) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	updateQuery := `
		UPDATE purchases 
		SET user_id = $2, store_id = $3, total_amount = $4, purchased_at = $5, status = $6, discount = $7, is_shared = $8, updated_at = $9
		WHERE id = $1
	`
	_, err = tx.Exec(ctx, updateQuery, p.ID, p.UserID, p.StoreID, p.TotalAmount, p.PurchasedAt, p.Status, p.Discount, p.IsShared, p.UpdatedAt)
	if err != nil {
		return fmt.Errorf("failed to update purchase: %w", err)
	}

	_, err = tx.Exec(ctx, `DELETE FROM purchase_items WHERE purchase_id = $1`, p.ID)
	if err != nil {
		return fmt.Errorf("failed to clean existing items: %w", err)
	}

	if len(p.Items) > 0 {
		rows := make([][]any, len(p.Items))
		for i := range p.Items {
			item := &p.Items[i]
			itemUUID := item.ID
			if itemUUID == uuid.Nil {
				itemUUID = uuid.New()
				item.ID = itemUUID
			}
			itemCreatedAt := item.CreatedAt
			if itemCreatedAt.IsZero() {
				itemCreatedAt = time.Now()
				item.CreatedAt = itemCreatedAt
			}
			rows[i] = []any{
				itemUUID, p.ID, item.RawDescription, item.Quantity, item.PackageSize, item.PackageUnit,
				item.TotalUnits, item.TotalPrice, item.UnitPrice, item.NormalizedPrice, item.Discount, item.CanonicalProductID, itemCreatedAt,
			}
		}

		_, err = tx.CopyFrom(
			ctx,
			pgx.Identifier{"purchase_items"},
			[]string{
				"id", "purchase_id", "raw_description", "quantity", "package_size", "package_unit",
				"total_units", "total_price", "unit_price", "normalized_price", "discount", "canonical_product_id", "created_at",
			},
			pgx.CopyFromRows(rows),
		)
		if err != nil {
			return fmt.Errorf("failed to batch re-insert purchase items via CopyFrom: %w", err)
		}
	}

	return tx.Commit(ctx)
}

func (r *purchaseRepo) UpdateDraftMetadata(ctx context.Context, id, userID uuid.UUID, origin domain.PurchaseOrigin) error {
	query := `
		UPDATE purchases
		SET user_id = COALESCE(NULLIF($2, '00000000-0000-0000-0000-000000000000'::uuid), user_id),
		    origin = COALESCE(NULLIF($3, ''), origin),
		    updated_at = $4
		WHERE id = $1 AND status = 'DRAFT'
	`
	res, err := r.pool.Exec(ctx, query, id, userID, string(origin), time.Now())
	if err != nil {
		return fmt.Errorf("failed to update draft metadata: %w", err)
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

func (r *purchaseRepo) GetPurchaseByID(ctx context.Context, id uuid.UUID) (*domain.Purchase, error) {
	query := `
		SELECT id, COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid), store_id, total_amount, purchased_at, status, origin, COALESCE(fiscal_key, ''), COALESCE(discount, 0), COALESCE(is_shared, TRUE), created_at, updated_at
		FROM purchases WHERE id = $1
	`
	var p domain.Purchase
	err := r.pool.QueryRow(ctx, query, id).Scan(
		&p.ID, &p.UserID, &p.StoreID, &p.TotalAmount, &p.PurchasedAt, &p.Status, &p.Origin, &p.FiscalKey, &p.Discount, &p.IsShared, &p.CreatedAt, &p.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	itemQuery := `
		SELECT pi.id, pi.purchase_id, pi.raw_description, pi.quantity, pi.package_size, pi.package_unit,
		       pi.total_units, pi.total_price, pi.unit_price, pi.normalized_price, COALESCE(pi.discount, 0),
		       pi.canonical_product_id, COALESCE(cp.name, ''), pi.created_at
		FROM purchase_items pi
		LEFT JOIN canonical_products cp ON cp.id = pi.canonical_product_id
		WHERE pi.purchase_id = $1
		ORDER BY pi.created_at ASC
	`
	rows, err := r.pool.Query(ctx, itemQuery, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	p.Items = make([]domain.PurchaseItem, 0, 32)
	for rows.Next() {
		var item domain.PurchaseItem
		if err := rows.Scan(
			&item.ID, &item.PurchaseID, &item.RawDescription, &item.Quantity, &item.PackageSize, &item.PackageUnit,
			&item.TotalUnits, &item.TotalPrice, &item.UnitPrice, &item.NormalizedPrice, &item.Discount,
			&item.CanonicalProductID, &item.CanonicalProductName, &item.CreatedAt,
		); err != nil {
			return nil, err
		}
		p.Items = append(p.Items, item)
	}

	return &p, nil
}

func (r *purchaseRepo) ListPurchases(ctx context.Context, limit int, offset int, status domain.PurchaseStatus) ([]domain.Purchase, error) {
	// id desempata compras com o mesmo purchased_at, para nenhuma repetir ou sumir entre páginas
	query := `
		SELECT id, COALESCE(user_id, '00000000-0000-0000-0000-000000000000'::uuid), store_id, total_amount, purchased_at, status, origin, COALESCE(fiscal_key, ''), COALESCE(discount, 0), COALESCE(is_shared, TRUE), created_at, updated_at
		FROM purchases
		WHERE ($3 = '' OR status = $3)
		ORDER BY purchased_at DESC, id DESC LIMIT $1 OFFSET $2
	`
	rows, err := r.pool.Query(ctx, query, limit, offset, string(status))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	purchases := make([]domain.Purchase, 0, limit)
	for rows.Next() {
		var p domain.Purchase
		if err := rows.Scan(
			&p.ID, &p.UserID, &p.StoreID, &p.TotalAmount, &p.PurchasedAt, &p.Status, &p.Origin, &p.FiscalKey, &p.Discount, &p.IsShared, &p.CreatedAt, &p.UpdatedAt,
		); err != nil {
			return nil, err
		}
		purchases = append(purchases, p)
	}
	return purchases, nil
}

func (r *purchaseRepo) DeletePurchase(ctx context.Context, id uuid.UUID) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	var exists bool
	err = tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM purchases WHERE id = $1)`, id).Scan(&exists)
	if err != nil {
		return err
	}
	if !exists {
		return pgx.ErrNoRows
	}

	_, err = tx.Exec(ctx, `DELETE FROM purchase_items WHERE purchase_id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete purchase items: %w", err)
	}

	_, err = tx.Exec(ctx, `DELETE FROM purchases WHERE id = $1`, id)
	if err != nil {
		return fmt.Errorf("failed to delete purchase: %w", err)
	}

	return tx.Commit(ctx)
}

func (r *purchaseRepo) ExistsByFiscalKey(ctx context.Context, fiscalKey string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM purchases WHERE fiscal_key = $1)`, fiscalKey).Scan(&exists)
	return exists, err
}

func (r *purchaseRepo) DeletePurchaseItem(ctx context.Context, purchaseID, itemID uuid.UUID) (*domain.Purchase, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	res, err := tx.Exec(ctx, `DELETE FROM purchase_items WHERE id = $1 AND purchase_id = $2`, itemID, purchaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to delete purchase item: %w", err)
	}
	if res.RowsAffected() == 0 {
		return nil, pgx.ErrNoRows
	}

	// Mesma regra do serviço (Confirm/Update): soma de (preço - desconto do item), menos o desconto da nota, com piso 0
	_, err = tx.Exec(ctx, `
		UPDATE purchases p
		SET total_amount = GREATEST(
		        (SELECT COALESCE(SUM(GREATEST(pi.total_price - COALESCE(pi.discount, 0), 0)), 0)
		         FROM purchase_items pi WHERE pi.purchase_id = p.id) - COALESCE(p.discount, 0),
		        0),
		    updated_at = $1
		WHERE p.id = $2`, time.Now(), purchaseID)
	if err != nil {
		return nil, fmt.Errorf("failed to update purchase after item deletion: %w", err)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}

	return r.GetPurchaseByID(ctx, purchaseID)
}

func (r *purchaseRepo) GetPriceComparison(ctx context.Context, canonicalProductID uuid.UUID) (*domain.PriceComparisonView, error) {
	var prodName, baseUnit string
	err := r.pool.QueryRow(ctx, `SELECT name, base_unit FROM canonical_products WHERE id = $1`, canonicalProductID).Scan(&prodName, &baseUnit)
	if err != nil {
		return nil, fmt.Errorf("canonical product not found: %w", err)
	}

	view := &domain.PriceComparisonView{
		CanonicalProductID: canonicalProductID.String(),
		ProductName:        prodName,
		BaseUnit:           baseUnit,
		RecentPurchases:    make([]domain.RecentItemPurchase, 0, 10),
	}

	summaryQuery := `
		SELECT MIN(pi.normalized_price), MAX(pi.normalized_price), AVG(pi.normalized_price)
		FROM purchase_items pi
		JOIN purchases p ON p.id = pi.purchase_id
		WHERE pi.canonical_product_id = $1 AND p.status = 'CONFIRMED'
	`
	var minP, maxP, avgP *float64
	err = r.pool.QueryRow(ctx, summaryQuery, canonicalProductID).Scan(&minP, &maxP, &avgP)
	if err == nil && minP != nil && maxP != nil && avgP != nil {
		view.LowestPricePerUnit = *minP
		view.HighestPricePerUnit = *maxP
		view.AveragePricePerUnit = *avgP
		if *maxP > 0 {
			view.MaxSavingsPercentage = ((*maxP - *minP) / *maxP) * 100
		}
	}

	cheapestQuery := `
		SELECT s.name, p.purchased_at
		FROM purchase_items pi
		JOIN purchases p ON p.id = pi.purchase_id
		JOIN stores s ON s.id = p.store_id
		WHERE pi.canonical_product_id = $1 AND p.status = 'CONFIRMED'
		ORDER BY pi.normalized_price ASC, p.purchased_at DESC
		LIMIT 1
	`
	_ = r.pool.QueryRow(ctx, cheapestQuery, canonicalProductID).Scan(&view.CheapestStoreName, &view.CheapestPurchaseDate)

	historyQuery := `
		SELECT 
			p.id, p.purchased_at, s.name, COALESCE(u.name, 'Não Definido'),
			pi.raw_description, CONCAT(pi.quantity, 'x ', pi.package_size, pi.package_unit),
			pi.normalized_price, pi.total_price
		FROM purchase_items pi
		JOIN purchases p ON p.id = pi.purchase_id
		JOIN stores s ON s.id = p.store_id
		LEFT JOIN household_users u ON u.id = p.user_id
		WHERE pi.canonical_product_id = $1 AND p.status = 'CONFIRMED'
		ORDER BY p.purchased_at DESC
		LIMIT 10
	`
	rows, err := r.pool.Query(ctx, historyQuery, canonicalProductID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var r domain.RecentItemPurchase
			_ = rows.Scan(&r.PurchaseID, &r.PurchasedAt, &r.StoreName, &r.BuyerName, &r.RawDescription, &r.PackageInfo, &r.NormalizedPrice, &r.TotalPrice)
			view.RecentPurchases = append(view.RecentPurchases, r)
		}
	}

	return view, nil
}

func (r *purchaseRepo) GetMonthlyOscillation(ctx context.Context, canonicalProductID uuid.UUID) (*domain.MonthlyPriceOscillation, error) {
	var prodName, baseUnit string
	err := r.pool.QueryRow(ctx, `SELECT name, base_unit FROM canonical_products WHERE id = $1`, canonicalProductID).Scan(&prodName, &baseUnit)
	if err != nil {
		return nil, fmt.Errorf("canonical product not found: %w", err)
	}

	oscillation := &domain.MonthlyPriceOscillation{
		CanonicalProductID: canonicalProductID.String(),
		ProductName:        prodName,
		BaseUnit:           baseUnit,
		Periods:            make([]domain.PeriodMetric, 0, 4),
	}

	periodsQuery := `
		SELECT 
			CASE 
				WHEN EXTRACT(DAY FROM p.purchased_at AT TIME ZONE $2) BETWEEN 1 AND 7 THEN 'Dias 01-07'
				WHEN EXTRACT(DAY FROM p.purchased_at AT TIME ZONE $2) BETWEEN 8 AND 14 THEN 'Dias 08-14'
				WHEN EXTRACT(DAY FROM p.purchased_at AT TIME ZONE $2) BETWEEN 15 AND 21 THEN 'Dias 15-21'
				ELSE 'Dias 22-31'
			END as period_label,
			AVG(pi.normalized_price) as avg_price,
			COUNT(pi.id) as item_count
		FROM purchase_items pi
		JOIN purchases p ON p.id = pi.purchase_id
		WHERE pi.canonical_product_id = $1 AND p.status = 'CONFIRMED'
		GROUP BY period_label
		ORDER BY period_label ASC
	`
	rows, err := r.pool.Query(ctx, periodsQuery, canonicalProductID, domain.AppTimezoneName())
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var m domain.PeriodMetric
		if err := rows.Scan(&m.PeriodLabel, &m.AveragePrice, &m.TotalCount); err != nil {
			return nil, err
		}
		oscillation.Periods = append(oscillation.Periods, m)
	}

	return oscillation, nil
}

func (r *purchaseRepo) GetGlobalSummary(ctx context.Context, month time.Time) (*domain.GlobalSummaryView, error) {
	startOfMonth, nextMonth := domain.MonthBounds(month)

	summary := &domain.GlobalSummaryView{
		SpendingByUser: make(map[string]float64),
		TopStores:      make([]domain.StoreShareMetric, 0, 5),
	}

	if err := r.pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(total_amount), 0), COUNT(id)
		FROM purchases
		WHERE purchased_at >= $1 AND purchased_at < $2 AND status = 'CONFIRMED'
	`, startOfMonth, nextMonth).Scan(&summary.CurrentMonthTotal, &summary.TotalPurchases); err != nil {
		return nil, fmt.Errorf("failed to query monthly global totals: %w", err)
	}

	userRows, err := r.pool.Query(ctx, `
		SELECT COALESCE(u.name, 'Não Definido'), SUM(p.total_amount)
		FROM purchases p
		LEFT JOIN household_users u ON u.id = p.user_id
		WHERE p.purchased_at >= $1 AND p.purchased_at < $2 AND p.status = 'CONFIRMED'
		GROUP BY u.id, u.name
	`, startOfMonth, nextMonth)
	if err != nil {
		return nil, fmt.Errorf("failed to query monthly spending by user: %w", err)
	}
	defer userRows.Close()
	for userRows.Next() {
		var name string
		var total float64
		if err := userRows.Scan(&name, &total); err != nil {
			return nil, fmt.Errorf("failed to scan monthly spending by user: %w", err)
		}
		key := name
		for i := 2; ; i++ { // moradores homônimos não podem somar gastos na mesma chave
			if _, taken := summary.SpendingByUser[key]; !taken {
				break
			}
			key = fmt.Sprintf("%s (%d)", name, i)
		}
		summary.SpendingByUser[key] = total
	}
	if err := userRows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating monthly spending by user: %w", err)
	}

	storeRows, err := r.pool.Query(ctx, `
		SELECT s.name, SUM(p.total_amount)
		FROM purchases p
		JOIN stores s ON s.id = p.store_id
		WHERE p.purchased_at >= $1 AND p.purchased_at < $2 AND p.status = 'CONFIRMED'
		GROUP BY s.name
		ORDER BY SUM(p.total_amount) DESC
		LIMIT 5
	`, startOfMonth, nextMonth)
	if err != nil {
		return nil, fmt.Errorf("failed to query monthly top stores: %w", err)
	}
	defer storeRows.Close()
	for storeRows.Next() {
		var s domain.StoreShareMetric
		if err := storeRows.Scan(&s.StoreName, &s.TotalSpent); err != nil {
			return nil, fmt.Errorf("failed to scan monthly top store: %w", err)
		}
		if summary.CurrentMonthTotal > 0 {
			s.Percentage = (s.TotalSpent / summary.CurrentMonthTotal) * 100
		}
		summary.TopStores = append(summary.TopStores, s)
	}
	if err := storeRows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating monthly top stores: %w", err)
	}

	return summary, nil
}

// catalogOrderBy traduz os valores de domain.CatalogSorts (já validados) em ORDER BY fixo; cp.id desempata entre páginas
var catalogOrderBy = map[string]string{
	"alpha-asc":      "cp.name ASC, cp.id ASC",
	"alpha-desc":     "cp.name DESC, cp.id ASC",
	"date-desc":      "COALESCE(ps.last_purchased_at, ri.purchased_at, cp.created_at) DESC NULLS LAST, cp.name ASC, cp.id ASC",
	"date-asc":       "COALESCE(ps.last_purchased_at, ri.purchased_at, cp.created_at) ASC NULLS FIRST, cp.name ASC, cp.id ASC",
	"price-asc":      "CASE WHEN ri.normalized_price > 0 THEN ri.normalized_price END ASC NULLS LAST, cp.name ASC, cp.id ASC",
	"purchases-desc": "COALESCE(ps.total_purchases, 0) DESC, cp.name ASC, cp.id ASC",
}

func (r *purchaseRepo) GetCatalogCategories(ctx context.Context) ([]string, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT DISTINCT TRIM(COALESCE(category, 'Geral')) AS c
		FROM canonical_products
		WHERE TRIM(COALESCE(category, 'Geral')) <> ''
		ORDER BY c
	`)
	if err != nil {
		return nil, fmt.Errorf("failed to query catalog categories: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r *purchaseRepo) GetCatalogWithPrices(ctx context.Context, q domain.CatalogQuery) ([]domain.CatalogItemView, error) {
	orderBy, ok := catalogOrderBy[q.Sort]
	if !ok {
		orderBy = catalogOrderBy["alpha-asc"]
	}
	query := fmt.Sprintf(`
		WITH product_stats AS (
			SELECT 
				pi.canonical_product_id,
				MAX(p.purchased_at) as last_purchased_at,
				COUNT(DISTINCT p.id) as total_purchases
			FROM purchase_items pi
			JOIN purchases p ON p.id = pi.purchase_id
			WHERE pi.canonical_product_id IS NOT NULL AND p.status = 'CONFIRMED'
			GROUP BY pi.canonical_product_id
		),
		ranked_items AS (
			SELECT 
				pi.canonical_product_id,
				pi.normalized_price,
				pi.package_size,
				pi.package_unit,
				s.id AS store_id,
				s.name AS store_name,
				COALESCE(s.address, '') AS store_address,
				p.purchased_at,
				ROW_NUMBER() OVER (
					PARTITION BY pi.canonical_product_id 
					ORDER BY pi.normalized_price ASC, p.purchased_at DESC
				) as rn
			FROM purchase_items pi
			JOIN purchases p ON p.id = pi.purchase_id
			JOIN stores s ON s.id = p.store_id
			WHERE pi.canonical_product_id IS NOT NULL AND p.status = 'CONFIRMED'
		)
		SELECT 
			cp.id,
			cp.name,
			COALESCE(cp.category, 'Geral'),
			cp.base_unit,
			COALESCE(ri.normalized_price, 0),
			COALESCE(ri.store_name, ''),
			ri.store_id,
			COALESCE(ri.store_address, ''),
			COALESCE(CONCAT(ri.package_size, ri.package_unit), ''),
			ri.purchased_at,
			ps.last_purchased_at,
			cp.created_at,
			COALESCE(ps.total_purchases, 0)
		FROM canonical_products cp
		LEFT JOIN ranked_items ri ON ri.canonical_product_id = cp.id AND ri.rn = 1
		LEFT JOIN product_stats ps ON ps.canonical_product_id = cp.id
		WHERE ($1 = '' OR strpos(LOWER(translate(cp.name || ' ' || COALESCE(cp.category, '') || ' ' || COALESCE(ri.store_name, ''), '%[1]s', '%[2]s')),
		                         LOWER(translate($1, '%[1]s', '%[2]s'))) > 0)
		  AND ($2 = '' OR TRIM(COALESCE(cp.category, 'Geral')) = $2)
		ORDER BY %[3]s
		LIMIT $3 OFFSET $4
	`, sqlAccentFrom, sqlAccentTo, orderBy)
	// shortcut: as CTEs agregam o catálogo inteiro a cada página; ok para centenas/milhares de produtos, revisar se o catálogo crescer muito
	rows, err := r.pool.Query(ctx, query, q.Search, q.Category, q.Limit, q.Offset)
	if err != nil {
		return nil, fmt.Errorf("failed to query catalog with prices: %w", err)
	}
	defer rows.Close()

	catalog := make([]domain.CatalogItemView, 0, 50)
	for rows.Next() {
		var (
			id              uuid.UUID
			name            string
			category        string
			baseUnit        string
			lowestPrice     float64
			storeName       string
			storeID         *uuid.UUID
			storeAddress    string
			packageInfo     string
			purchasedAt     *time.Time
			lastPurchasedAt *time.Time
			createdAt       *time.Time
			totalPurchases  int
		)
		if err := rows.Scan(&id, &name, &category, &baseUnit, &lowestPrice, &storeName, &storeID, &storeAddress, &packageInfo, &purchasedAt, &lastPurchasedAt, &createdAt, &totalPurchases); err != nil {
			return nil, err
		}

		var storeIDStr *string
		if storeID != nil {
			s := storeID.String()
			storeIDStr = &s
		}

		catalog = append(catalog, domain.CatalogItemView{
			ID:                   id.String(),
			Name:                 name,
			Category:             category,
			BaseUnit:             baseUnit,
			LowestPricePerUnit:   lowestPrice,
			CheapestStoreName:    storeName,
			CheapestStoreID:      storeIDStr,
			CheapestStoreAddress: storeAddress,
			CheapestPackageInfo:  packageInfo,
			CheapestPurchaseDate: purchasedAt,
			LastPurchasedAt:      lastPurchasedAt,
			CreatedAt:            createdAt,
			TotalPurchases:       totalPurchases,
		})
	}
	return catalog, nil
}
