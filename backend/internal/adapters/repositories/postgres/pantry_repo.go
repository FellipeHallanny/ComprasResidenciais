package postgres

import (
	"context"
	"errors"
	"fmt"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pantryRepo struct {
	pool *pgxpool.Pool
}

func NewPantryRepository(pool *pgxpool.Pool) ports.PantryRepository {
	return &pantryRepo{pool: pool}
}

func (r *pantryRepo) UpsertPantryItem(ctx context.Context, item *domain.PantryItem) error {
	if item.ID == uuid.Nil {
		item.ID = uuid.New()
	}
	now := time.Now()
	if item.CreatedAt.IsZero() {
		item.CreatedAt = now
	}
	item.UpdatedAt = now

	query := `
		INSERT INTO pantry_items (
			id, canonical_product_id, is_monitored, status, avg_cycle_days,
			daily_consumption_rate, last_purchased_at, last_purchase_quantity,
			predicted_depletion_at, alert_threshold_days, last_alerted_at, manual_override_at,
			created_at, updated_at
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		ON CONFLICT (household_id, canonical_product_id) DO UPDATE SET
			is_monitored = EXCLUDED.is_monitored,
			status = EXCLUDED.status,
			avg_cycle_days = EXCLUDED.avg_cycle_days,
			daily_consumption_rate = EXCLUDED.daily_consumption_rate,
			last_purchased_at = EXCLUDED.last_purchased_at,
			last_purchase_quantity = EXCLUDED.last_purchase_quantity,
			predicted_depletion_at = EXCLUDED.predicted_depletion_at,
			alert_threshold_days = EXCLUDED.alert_threshold_days,
			last_alerted_at = COALESCE(EXCLUDED.last_alerted_at, pantry_items.last_alerted_at),
			manual_override_at = EXCLUDED.manual_override_at,
			updated_at = EXCLUDED.updated_at
		RETURNING id;
	`

	err := r.pool.QueryRow(ctx, query,
		item.ID,
		item.CanonicalProductID,
		item.IsMonitored,
		item.Status,
		item.AvgCycleDays,
		item.DailyConsumptionRate,
		item.LastPurchasedAt,
		item.LastPurchaseQuantity,
		item.PredictedDepletionAt,
		item.AlertThresholdDays,
		item.LastAlertedAt,
		item.ManualOverrideAt,
		item.CreatedAt,
		item.UpdatedAt,
	).Scan(&item.ID)

	if err != nil {
		return fmt.Errorf("failed to upsert pantry item: %w", err)
	}
	return nil
}

func (r *pantryRepo) GetByCanonicalProductID(ctx context.Context, canonicalProductID uuid.UUID) (*domain.PantryItem, error) {
	query := `
		SELECT 
			id, canonical_product_id, is_monitored, status, avg_cycle_days,
			daily_consumption_rate, last_purchased_at, last_purchase_quantity,
			predicted_depletion_at, alert_threshold_days, last_alerted_at, manual_override_at,
			created_at, updated_at
		FROM pantry_items
		WHERE canonical_product_id = $1;
	`
	row := r.pool.QueryRow(ctx, query, canonicalProductID)
	item := &domain.PantryItem{}
	err := row.Scan(
		&item.ID,
		&item.CanonicalProductID,
		&item.IsMonitored,
		&item.Status,
		&item.AvgCycleDays,
		&item.DailyConsumptionRate,
		&item.LastPurchasedAt,
		&item.LastPurchaseQuantity,
		&item.PredictedDepletionAt,
		&item.AlertThresholdDays,
		&item.LastAlertedAt,
		&item.ManualOverrideAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get pantry item by canonical product: %w", err)
	}
	return item, nil
}

func (r *pantryRepo) GetByID(ctx context.Context, id uuid.UUID) (*domain.PantryItem, error) {
	query := `
		SELECT 
			id, canonical_product_id, is_monitored, status, avg_cycle_days,
			daily_consumption_rate, last_purchased_at, last_purchase_quantity,
			predicted_depletion_at, alert_threshold_days, last_alerted_at, manual_override_at,
			created_at, updated_at
		FROM pantry_items
		WHERE id = $1;
	`
	row := r.pool.QueryRow(ctx, query, id)
	item := &domain.PantryItem{}
	err := row.Scan(
		&item.ID,
		&item.CanonicalProductID,
		&item.IsMonitored,
		&item.Status,
		&item.AvgCycleDays,
		&item.DailyConsumptionRate,
		&item.LastPurchasedAt,
		&item.LastPurchaseQuantity,
		&item.PredictedDepletionAt,
		&item.AlertThresholdDays,
		&item.LastAlertedAt,
		&item.ManualOverrideAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get pantry item by id: %w", err)
	}
	return item, nil
}

func (r *pantryRepo) ListAllViews(ctx context.Context) ([]domain.PantryItemView, error) {
	now := time.Now()
	query := `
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
				s.name AS store_name,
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
			COALESCE(pan.id, cp.id) as pantry_id,
			cp.id as canonical_product_id,
			cp.name as product_name,
			COALESCE(cp.category, 'Geral') as category,
			cp.base_unit,
			COALESCE(pan.status, 'IN_STOCK') as status,
			COALESCE(pan.is_monitored, true) as is_monitored,
			pan.avg_cycle_days,
			pan.daily_consumption_rate,
			pan.last_purchase_quantity,
			COALESCE(pan.last_purchased_at, ps.last_purchased_at) as last_purchased_at,
			pan.predicted_depletion_at,
			pan.manual_override_at,
			COALESCE(pan.alert_threshold_days, 3) as alert_threshold_days,
			COALESCE(ri.normalized_price, 0) as lowest_price_per_unit,
			COALESCE(ri.store_name, '') as cheapest_store_name,
			COALESCE(CONCAT(ri.package_size, ' ', ri.package_unit), '') as cheapest_package_info,
			COALESCE(ps.total_purchases, 0) as total_purchases
		FROM canonical_products cp
		LEFT JOIN pantry_items pan ON pan.canonical_product_id = cp.id
		LEFT JOIN product_stats ps ON ps.canonical_product_id = cp.id
		LEFT JOIN ranked_items ri ON ri.canonical_product_id = cp.id AND ri.rn = 1
		ORDER BY 
			CASE 
				WHEN pan.status = 'OUT_OF_STOCK' THEN 1
				WHEN pan.status = 'RUNNING_LOW' THEN 2
				ELSE 3
			END ASC,
			pan.predicted_depletion_at ASC NULLS LAST,
			cp.name ASC;
	`

	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query pantry item views: %w", err)
	}
	defer rows.Close()

	var items []domain.PantryItemView
	for rows.Next() {
		var v domain.PantryItemView
		var pantryID uuid.UUID
		var canonicalID uuid.UUID
		var statusStr string

		err := rows.Scan(
			&pantryID,
			&canonicalID,
			&v.ProductName,
			&v.Category,
			&v.BaseUnit,
			&statusStr,
			&v.IsMonitored,
			&v.AvgCycleDays,
			&v.DailyConsumptionRate,
			&v.LastPurchaseQuantity,
			&v.LastPurchasedAt,
			&v.PredictedDepletionAt,
			&v.ManualOverrideAt,
			&v.AlertThresholdDays,
			&v.LowestPricePerUnit,
			&v.CheapestStoreName,
			&v.CheapestPackageInfo,
			&v.TotalPurchases,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan pantry item view: %w", err)
		}

		v.ID = pantryID.String()
		v.CanonicalProductID = canonicalID.String()
		v.Status = domain.PantryItemStatus(statusStr)

		if v.PredictedDepletionAt != nil {
			diff := v.PredictedDepletionAt.Sub(now)
			days := int(diff.Hours() / 24)
			v.DaysRemaining = &days
		}

		items = append(items, v)
	}

	if items == nil {
		items = []domain.PantryItemView{}
	}
	return items, nil
}

func (r *pantryRepo) UpdateStatus(ctx context.Context, id uuid.UUID, status domain.PantryItemStatus) error {
	now := time.Now()
	// Tenta atualizar registro existente por id OU por canonical_product_id
	query := `
		UPDATE pantry_items 
		SET status = $1, manual_override_at = $2, updated_at = $2
		WHERE id = $3 OR canonical_product_id = $3;
	`
	cmdTag, err := r.pool.Exec(ctx, query, status, now, id)
	if err != nil {
		return fmt.Errorf("failed to update pantry item status: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		// Se ainda não existia linha para esse produto na despensa, faz upsert garantido
		upsertQuery := `
			INSERT INTO pantry_items (
				id, canonical_product_id, status, is_monitored, manual_override_at, created_at, updated_at
			) VALUES (
				gen_random_uuid(), $1, $2, true, $3, $3, $3
			)
			ON CONFLICT (household_id, canonical_product_id) DO UPDATE SET
				status = EXCLUDED.status,
				manual_override_at = EXCLUDED.manual_override_at,
				updated_at = EXCLUDED.updated_at;
		`
		if _, err := r.pool.Exec(ctx, upsertQuery, id, status, now); err != nil {
			return fmt.Errorf("failed to upsert pantry item status: %w", err)
		}
	}
	return nil
}

func (r *pantryRepo) ToggleMonitored(ctx context.Context, id uuid.UUID, isMonitored bool) error {
	now := time.Now()
	query := `
		UPDATE pantry_items 
		SET is_monitored = $1, updated_at = $2
		WHERE id = $3 OR canonical_product_id = $3;
	`
	cmdTag, err := r.pool.Exec(ctx, query, isMonitored, now, id)
	if err != nil {
		return fmt.Errorf("failed to toggle pantry monitored: %w", err)
	}
	if cmdTag.RowsAffected() == 0 {
		upsertQuery := `
			INSERT INTO pantry_items (
				id, canonical_product_id, is_monitored, status, created_at, updated_at
			) VALUES (
				gen_random_uuid(), $1, $2, 'IN_STOCK', $3, $3
			)
			ON CONFLICT (household_id, canonical_product_id) DO UPDATE SET
				is_monitored = EXCLUDED.is_monitored,
				updated_at = EXCLUDED.updated_at;
		`
		if _, err := r.pool.Exec(ctx, upsertQuery, id, isMonitored, now); err != nil {
			return fmt.Errorf("failed to upsert pantry item monitored: %w", err)
		}
	}
	return nil
}

func (r *pantryRepo) ListItemsPendingAlert(ctx context.Context, horizonDays int) ([]domain.PantryAlertItem, error) {
	now := time.Now()
	if horizonDays <= 0 {
		horizonDays = 3
	}

	query := `
		WITH ranked_items AS (
			SELECT 
				pi.canonical_product_id,
				pi.normalized_price,
				pi.package_size,
				pi.package_unit,
				s.name AS store_name,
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
			pan.id as pantry_item_id,
			cp.id as canonical_product_id,
			cp.name as product_name,
			COALESCE(cp.category, 'Geral') as category,
			cp.base_unit,
			pan.avg_cycle_days,
			pan.last_purchased_at,
			pan.predicted_depletion_at,
			COALESCE(ri.normalized_price, 0) as lowest_price_per_unit,
			COALESCE(ri.store_name, '') as cheapest_store_name,
			COALESCE(CONCAT(ri.package_size, ' ', ri.package_unit), '') as cheapest_package_info
		FROM pantry_items pan
		JOIN canonical_products cp ON cp.id = pan.canonical_product_id
		LEFT JOIN ranked_items ri ON ri.canonical_product_id = cp.id AND ri.rn = 1
		WHERE pan.is_monitored = true
		  AND pan.predicted_depletion_at IS NOT NULL
		  AND pan.predicted_depletion_at <= (NOW() + ($1 || ' days')::INTERVAL)
		  AND (pan.last_alerted_at IS NULL OR pan.last_alerted_at < CURRENT_DATE)
		  AND NOT (
		      pan.status = 'IN_STOCK'
		      AND pan.manual_override_at IS NOT NULL
		      AND (pan.last_purchased_at IS NULL OR pan.manual_override_at > pan.last_purchased_at)
		  )
		ORDER BY pan.predicted_depletion_at ASC;
	`

	rows, err := r.pool.Query(ctx, query, horizonDays)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending alert items: %w", err)
	}
	defer rows.Close()

	var alerts []domain.PantryAlertItem
	for rows.Next() {
		var a domain.PantryAlertItem
		var pID uuid.UUID
		var cID uuid.UUID
		var predAt time.Time

		err := rows.Scan(
			&pID,
			&cID,
			&a.ProductName,
			&a.Category,
			&a.BaseUnit,
			&a.AvgCycleDays,
			&a.LastPurchasedAt,
			&predAt,
			&a.LowestPricePerUnit,
			&a.CheapestStoreName,
			&a.CheapestPackageInfo,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan pending alert item: %w", err)
		}

		a.PantryItemID = pID.String()
		a.CanonicalProductID = cID.String()

		diff := predAt.Sub(now)
		days := int(diff.Hours() / 24)
		if days < 0 {
			days = 0
		}
		a.DaysRemaining = days

		alerts = append(alerts, a)
	}

	if alerts == nil {
		alerts = []domain.PantryAlertItem{}
	}
	return alerts, nil
}

func (r *pantryRepo) MarkAlertSent(ctx context.Context, id uuid.UUID, alertedAt time.Time) error {
	query := `
		UPDATE pantry_items 
		SET last_alerted_at = $1, updated_at = NOW()
		WHERE id = $2;
	`
	_, err := r.pool.Exec(ctx, query, alertedAt, id)
	return err
}

func (r *pantryRepo) GetProductPurchaseHistory(ctx context.Context, canonicalProductID uuid.UUID) ([]ports.ProductPurchasePoint, error) {
	// Um ponto por COMPRA (não por item): duas marcas do mesmo produto na mesma nota
	// não podem virar duas "reposições" nem dividir a quantidade da última compra.
	query := `
		SELECT
			p.purchased_at,
			SUM(pi.total_units),
			SUM(pi.quantity),
			MAX(pi.package_size),
			MAX(pi.package_unit)
		FROM purchase_items pi
		JOIN purchases p ON p.id = pi.purchase_id
		WHERE pi.canonical_product_id = $1 AND p.status = 'CONFIRMED'
		GROUP BY p.id, p.purchased_at
		ORDER BY p.purchased_at ASC;
	`
	rows, err := r.pool.Query(ctx, query, canonicalProductID)
	if err != nil {
		return nil, fmt.Errorf("failed to query product purchase history: %w", err)
	}
	defer rows.Close()

	var points []ports.ProductPurchasePoint
	for rows.Next() {
		var pt ports.ProductPurchasePoint
		err := rows.Scan(
			&pt.PurchasedAt,
			&pt.TotalUnits,
			&pt.Quantity,
			&pt.PackageSize,
			&pt.PackageUnit,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan product purchase point: %w", err)
		}
		points = append(points, pt)
	}

	return points, nil
}

func (r *pantryRepo) GetAllProductsPurchaseHistory(ctx context.Context) (map[uuid.UUID][]ports.ProductPurchasePoint, error) {
	query := `
		SELECT
			pi.canonical_product_id,
			p.purchased_at,
			SUM(pi.total_units),
			SUM(pi.quantity),
			MAX(pi.package_size),
			MAX(pi.package_unit)
		FROM purchase_items pi
		JOIN purchases p ON p.id = pi.purchase_id
		WHERE pi.canonical_product_id IS NOT NULL AND p.status = 'CONFIRMED'
		GROUP BY pi.canonical_product_id, p.id, p.purchased_at
		ORDER BY pi.canonical_product_id, p.purchased_at ASC;
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to query all products purchase history: %w", err)
	}
	defer rows.Close()

	history := make(map[uuid.UUID][]ports.ProductPurchasePoint)
	for rows.Next() {
		var canonicalID uuid.UUID
		var pt ports.ProductPurchasePoint
		if err := rows.Scan(
			&canonicalID,
			&pt.PurchasedAt,
			&pt.TotalUnits,
			&pt.Quantity,
			&pt.PackageSize,
			&pt.PackageUnit,
		); err != nil {
			return nil, fmt.Errorf("failed to scan product purchase point: %w", err)
		}
		history[canonicalID] = append(history[canonicalID], pt)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating products purchase history: %w", err)
	}

	return history, nil
}

func (r *pantryRepo) ListAllPantryItems(ctx context.Context) (map[uuid.UUID]*domain.PantryItem, error) {
	query := `
		SELECT
			id, canonical_product_id, is_monitored, status, avg_cycle_days,
			daily_consumption_rate, last_purchased_at, last_purchase_quantity,
			predicted_depletion_at, alert_threshold_days, last_alerted_at, manual_override_at,
			created_at, updated_at
		FROM pantry_items;
	`
	rows, err := r.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("failed to list all pantry items: %w", err)
	}
	defer rows.Close()

	items := make(map[uuid.UUID]*domain.PantryItem)
	for rows.Next() {
		item := &domain.PantryItem{}
		if err := rows.Scan(
			&item.ID,
			&item.CanonicalProductID,
			&item.IsMonitored,
			&item.Status,
			&item.AvgCycleDays,
			&item.DailyConsumptionRate,
			&item.LastPurchasedAt,
			&item.LastPurchaseQuantity,
			&item.PredictedDepletionAt,
			&item.AlertThresholdDays,
			&item.LastAlertedAt,
			&item.ManualOverrideAt,
			&item.CreatedAt,
			&item.UpdatedAt,
		); err != nil {
			return nil, fmt.Errorf("failed to scan pantry item: %w", err)
		}
		items[item.CanonicalProductID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed iterating pantry items: %w", err)
	}

	return items, nil
}
