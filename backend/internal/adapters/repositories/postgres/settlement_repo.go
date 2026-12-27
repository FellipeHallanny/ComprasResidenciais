package postgres

import (
	"context"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type settlementRepo struct {
	pool *pgxpool.Pool
}

// NewSettlementRepository cria nova instância do repositório de rateio e conciliação
func NewSettlementRepository(pool *pgxpool.Pool) ports.SettlementRepository {
	return &settlementRepo{pool: pool}
}

// GetCumulativeData busca os moradores ativos, os totais gastos em compras compartilhadas e as transferências históricas
func (r *settlementRepo) GetCumulativeData(ctx context.Context) ([]domain.User, map[uuid.UUID]float64, []domain.SettlementTransfer, error) {
	// 1. Busca todos os moradores, inclusive bloqueados: o serviço decide quem entra na divisão
	// (bloqueados não dividem gastos, mas o que pagaram ou transferiram continua contando)
	userQuery := `
		SELECT id, name, COALESCE(email, ''), COALESCE(phone, ''), COALESCE(password_hash, ''),
		       COALESCE(role, 'MEMBER'), is_blocked, telegram_chat_id, COALESCE(telegram_username, ''),
		       COALESCE(pix_key, ''), COALESCE(pix_key_type, 'CPF'), COALESCE(pix_city, 'SAO PAULO'),
		       COALESCE(split_weight, 1.00), created_at, updated_at, household_id
		FROM household_users
		ORDER BY name ASC
	`
	rows, err := r.pool.Query(ctx, userQuery)
	if err != nil {
		return nil, nil, nil, err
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
			return nil, nil, nil, err
		}
		u.TelegramChatID = tgChatID
		u.TelegramUsername = tgUsername
		users = append(users, u)
	}

	// 2. Busca o montante gasto compartilhado por morador (apenas compras confirmadas e compartilhadas)
	spendingQuery := `
		SELECT user_id, COALESCE(SUM(total_amount), 0.00) AS total_spent -- total_amount já é líquido de descontos
		FROM purchases
		WHERE status = 'CONFIRMED'
		  AND is_shared = TRUE
		  AND user_id IS NOT NULL
		GROUP BY user_id
	`
	sRows, err := r.pool.Query(ctx, spendingQuery)
	if err != nil {
		return nil, nil, nil, err
	}
	defer sRows.Close()

	spendingMap := make(map[uuid.UUID]float64, len(users))
	for sRows.Next() {
		var userID uuid.UUID
		var totalSpent float64
		if err := sRows.Scan(&userID, &totalSpent); err != nil {
			return nil, nil, nil, err
		}
		spendingMap[userID] = totalSpent
	}

	// 3. Busca todas as transferências realizadas entre moradores
	transfersQuery := `
		SELECT st.id, st.from_user_id, uf.name AS from_user_name,
		       st.to_user_id, ut.name AS to_user_name,
		       st.amount, st.transferred_at, st.payment_method,
		       COALESCE(st.tx_id, ''), COALESCE(st.notes, ''),
		       st.created_by_user_id, st.created_at
		FROM settlement_transfers st
		JOIN household_users uf ON st.from_user_id = uf.id
		JOIN household_users ut ON st.to_user_id = ut.id
		ORDER BY st.transferred_at ASC
	`
	tRows, err := r.pool.Query(ctx, transfersQuery)
	if err != nil {
		return nil, nil, nil, err
	}
	defer tRows.Close()

	transfers := make([]domain.SettlementTransfer, 0, 32)
	for tRows.Next() {
		var t domain.SettlementTransfer
		if err := tRows.Scan(
			&t.ID, &t.FromUserID, &t.FromUserName,
			&t.ToUserID, &t.ToUserName,
			&t.Amount, &t.TransferredAt, &t.PaymentMethod,
			&t.TxID, &t.Notes,
			&t.CreatedByUserID, &t.CreatedAt,
		); err != nil {
			return nil, nil, nil, err
		}
		transfers = append(transfers, t)
	}

	return users, spendingMap, transfers, nil
}

// CreateTransfer insere uma nova transferência liquidada
func (r *settlementRepo) CreateTransfer(ctx context.Context, t *domain.SettlementTransfer) error {
	query := `
		INSERT INTO settlement_transfers (id, from_user_id, to_user_id, amount, transferred_at, payment_method, tx_id, notes, created_by_user_id, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
	`
	_, err := r.pool.Exec(ctx, query,
		t.ID, t.FromUserID, t.ToUserID, t.Amount, t.TransferredAt, t.PaymentMethod, t.TxID, t.Notes, t.CreatedByUserID, t.CreatedAt,
	)
	return err
}

// ListRecentTransfers retorna as transferências mais recentes ordenadas por data
func (r *settlementRepo) ListRecentTransfers(ctx context.Context, limit int) ([]domain.SettlementTransfer, error) {
	query := `
		SELECT st.id, st.from_user_id, uf.name AS from_user_name,
		       st.to_user_id, ut.name AS to_user_name,
		       st.amount, st.transferred_at, st.payment_method,
		       COALESCE(st.tx_id, ''), COALESCE(st.notes, ''),
		       st.created_by_user_id, st.created_at
		FROM settlement_transfers st
		JOIN household_users uf ON st.from_user_id = uf.id
		JOIN household_users ut ON st.to_user_id = ut.id
		ORDER BY st.transferred_at DESC
		LIMIT $1
	`
	rows, err := r.pool.Query(ctx, query, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	transfers := make([]domain.SettlementTransfer, 0, limit)
	for rows.Next() {
		var t domain.SettlementTransfer
		if err := rows.Scan(
			&t.ID, &t.FromUserID, &t.FromUserName,
			&t.ToUserID, &t.ToUserName,
			&t.Amount, &t.TransferredAt, &t.PaymentMethod,
			&t.TxID, &t.Notes,
			&t.CreatedByUserID, &t.CreatedAt,
		); err != nil {
			return nil, err
		}
		transfers = append(transfers, t)
	}

	return transfers, nil
}

// UpdateUserSplitConfig atualiza a chave Pix, tipo, cidade e peso de rateio do morador
func (r *settlementRepo) UpdateUserSplitConfig(ctx context.Context, userID uuid.UUID, pixKey, pixKeyType, pixCity string, splitWeight float64) error {
	query := `
		UPDATE household_users
		SET pix_key = $2, pix_key_type = $3, pix_city = $4, split_weight = $5, updated_at = $6
		WHERE id = $1
	`
	res, err := r.pool.Exec(ctx, query, userID, pixKey, pixKeyType, pixCity, splitWeight, time.Now())
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}

// UpdatePurchaseShared atualiza a flag is_shared da compra
func (r *settlementRepo) UpdatePurchaseShared(ctx context.Context, purchaseID uuid.UUID, isShared bool) error {
	query := `
		UPDATE purchases
		SET is_shared = $2, updated_at = $3
		WHERE id = $1
	`
	res, err := r.pool.Exec(ctx, query, purchaseID, isShared, time.Now())
	if err != nil {
		return err
	}
	if res.RowsAffected() == 0 {
		return pgx.ErrNoRows
	}
	return nil
}
