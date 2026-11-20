package services

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/google/uuid"
)

// PantryNotifier define o contrato para envio de alertas proativos para a residência
type PantryNotifier interface {
	SendPantryAlert(ctx context.Context, alert domain.PantryAlertItem) error
}

type pantryService struct {
	pantryRepo ports.PantryRepository
	notifier   PantryNotifier
}

// NewPantryService instancia o serviço da Despensa Inteligente
func NewPantryService(pantryRepo ports.PantryRepository, notifier PantryNotifier) ports.PantryService {
	return &pantryService{
		pantryRepo: pantryRepo,
		notifier:   notifier,
	}
}

func (s *pantryService) ListPantryItems(ctx context.Context) ([]domain.PantryItemView, error) {
	items, err := s.pantryRepo.ListAllViews(ctx)
	if err != nil {
		return nil, fmt.Errorf("failed to list pantry items: %w", err)
	}

	for i := range items {
		it := &items[i]

		// Se o usuário realizou um override manual e não houve compra posterior, RESPEITA o status manual!
		if it.ManualOverrideAt != nil && (it.LastPurchasedAt == nil || it.ManualOverrideAt.After(*it.LastPurchasedAt)) {
			continue
		}

		// Caso contrário, avalia dinamicamente pelo tempo restante
		if it.DaysRemaining != nil {
			if *it.DaysRemaining <= 0 {
				it.Status = domain.PantryStatusOutOfStock
			} else if *it.DaysRemaining <= it.AlertThresholdDays {
				it.Status = domain.PantryStatusRunningLow
			} else {
				it.Status = domain.PantryStatusInStock
			}
		}
	}

	return items, nil
}

func (s *pantryService) UpdateItemStatus(ctx context.Context, id uuid.UUID, status domain.PantryItemStatus) error {
	normalized := domain.PantryItemStatus(strings.ToUpper(strings.TrimSpace(string(status))))
	switch normalized {
	case domain.PantryStatusInStock, domain.PantryStatusRunningLow, domain.PantryStatusOutOfStock:
		return s.pantryRepo.UpdateStatus(ctx, id, normalized)
	default:
		return fmt.Errorf("invalid status '%s': must be IN_STOCK, RUNNING_LOW, or OUT_OF_STOCK", status)
	}
}

func (s *pantryService) ToggleItemMonitored(ctx context.Context, id uuid.UUID, isMonitored bool) error {
	return s.pantryRepo.ToggleMonitored(ctx, id, isMonitored)
}

func (s *pantryService) RecalculateProductConsumption(ctx context.Context, canonicalProductID uuid.UUID) error {
	history, err := s.pantryRepo.GetProductPurchaseHistory(ctx, canonicalProductID)
	if err != nil {
		return fmt.Errorf("failed to get product purchase history: %w", err)
	}

	if len(history) == 0 {
		return nil
	}

	item, err := s.pantryRepo.GetByCanonicalProductID(ctx, canonicalProductID)
	if err != nil {
		return fmt.Errorf("failed to get pantry item: %w", err)
	}

	now := time.Now()
	if item == nil {
		item = &domain.PantryItem{
			ID:                 uuid.New(),
			CanonicalProductID: canonicalProductID,
			IsMonitored:        true,
			Status:             domain.PantryStatusInStock,
			AlertThresholdDays: 3,
			CreatedAt:          now,
			UpdatedAt:          now,
		}
	}

	n := len(history)
	latest := history[n-1]
	item.LastPurchasedAt = &latest.PurchasedAt
	item.LastPurchaseQuantity = &latest.TotalUnits

	// Só limpa o override manual se houver uma nova compra POSTERIOR ao override
	hasNewPurchaseAfterOverride := item.ManualOverrideAt == nil || latest.PurchasedAt.After(*item.ManualOverrideAt)
	if hasNewPurchaseAfterOverride {
		item.ManualOverrideAt = nil
	}

	if n == 1 {
		if hasNewPurchaseAfterOverride {
			item.Status = domain.PantryStatusInStock
		}
		return s.pantryRepo.UpsertPantryItem(ctx, item)
	}

	// 2 ou mais compras: executa o algoritmo de Burn Rate / Intervalo Ponderado
	first := history[0]
	totalDays := latest.PurchasedAt.Sub(first.PurchasedAt).Hours() / 24.0
	if totalDays <= 0 {
		totalDays = 1.0
	}

	avgCycleDays := totalDays / float64(n-1)
	item.AvgCycleDays = &avgCycleDays

	// Unidades consumidas até a penúltima compra (índice 0 até n-2)
	unitsConsumed := 0.0
	for i := 0; i < n-1; i++ {
		unitsConsumed += history[i].TotalUnits
	}

	var predictedDepletion time.Time
	// Modo 1: Burn Rate (volume por dia)
	if totalDays > 0 && unitsConsumed > 0 && latest.TotalUnits > 0 {
		dailyRate := unitsConsumed / totalDays
		item.DailyConsumptionRate = &dailyRate

		durationDays := latest.TotalUnits / dailyRate
		if durationDays < 1.0 {
			durationDays = 1.0
		}
		predictedDepletion = latest.PurchasedAt.Add(time.Duration(durationDays*24) * time.Hour)
	} else if avgCycleDays > 0 {
		// Modo 2: Fallback por média de dias
		predictedDepletion = latest.PurchasedAt.Add(time.Duration(avgCycleDays*24) * time.Hour)
	} else {
		predictedDepletion = latest.PurchasedAt.Add(18 * 24 * time.Hour)
	}

	item.PredictedDepletionAt = &predictedDepletion
	if hasNewPurchaseAfterOverride {
		item.Status = item.EvaluateStatus(now)
	}

	return s.pantryRepo.UpsertPantryItem(ctx, item)
}

func (s *pantryService) RecalculateAllPantryItems(ctx context.Context) error {
	ids, err := s.pantryRepo.GetAllCanonicalProductIDs(ctx)
	if err != nil {
		return fmt.Errorf("failed to get canonical products: %w", err)
	}

	for _, id := range ids {
		if err := s.RecalculateProductConsumption(ctx, id); err != nil {
			slog.Warn("Failed to recalculate pantry consumption for product", "canonical_product_id", id, "error", err)
		}
	}
	return nil
}

func (s *pantryService) CheckAndDispatchPantryAlerts(ctx context.Context) ([]domain.PantryAlertItem, error) {
	alerts, err := s.pantryRepo.ListItemsPendingAlert(ctx, 3)
	if err != nil {
		return nil, fmt.Errorf("failed to query pending pantry alerts: %w", err)
	}

	if len(alerts) == 0 {
		return alerts, nil
	}

	now := time.Now()
	for _, alert := range alerts {
		if s.notifier != nil {
			if err := s.notifier.SendPantryAlert(ctx, alert); err != nil {
				slog.Error("Failed to send pantry alert via notifier", "product_name", alert.ProductName, "error", err)
				continue
			}
		}

		pID, err := uuid.Parse(alert.PantryItemID)
		if err == nil {
			if err := s.pantryRepo.MarkAlertSent(ctx, pID, now); err != nil {
				slog.Warn("Failed to mark alert as sent", "pantry_item_id", alert.PantryItemID, "error", err)
			}
		}
	}

	return alerts, nil
}
