package services

import (
	"context"
	"errors"
	"math"
	"sort"
	"strings"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/google/uuid"
)

type settlementService struct {
	repo ports.SettlementRepository
}

// NewSettlementService instancia o serviço de conciliação financeira doméstica
func NewSettlementService(repo ports.SettlementRepository) ports.SettlementService {
	return &settlementService{repo: repo}
}

func (s *settlementService) GetHouseholdBalance(ctx context.Context) (*domain.HouseholdBalanceView, error) {
	users, spendingMap, transfers, err := s.repo.GetCumulativeData(ctx)
	if err != nil {
		return nil, err
	}

	if len(users) == 0 {
		return &domain.HouseholdBalanceView{
			TotalSharedSpent:   0,
			UserBalances:       []domain.UserBalanceDetail{},
			SuggestedTransfers: []domain.SuggestedTransfer{},
			RecentTransfers:    []domain.SettlementTransfer{},
		}, nil
	}

	// 1. Calcula o total gasto compartilhado e a soma dos pesos de rateio
	totalSharedSpent := 0.0
	for _, spent := range spendingMap {
		totalSharedSpent += spent
	}

	// Morador bloqueado tem peso 0: não divide os gastos, mas o que pagou ou transferiu continua no saldo
	weightOf := func(u domain.User) float64 {
		if u.IsBlocked {
			return 0
		}
		if u.SplitWeight <= 0 {
			return 1.0
		}
		return u.SplitWeight
	}

	totalWeight := 0.0
	for _, u := range users {
		totalWeight += weightOf(u)
	}
	if totalWeight <= 0 {
		totalWeight = 1.0 // nenhum morador ativo: evita divisão por zero
	}

	// 2. Calcula saldo de transferências realizadas por usuário
	netTransfersMap := make(map[uuid.UUID]float64, len(users))
	for _, t := range transfers {
		netTransfersMap[t.FromUserID] += t.Amount
		netTransfersMap[t.ToUserID] -= t.Amount
	}

	// 3. Monta os balanços detalhados
	userBalances := make([]domain.UserBalanceDetail, 0, len(users))
	userMap := make(map[uuid.UUID]domain.User, len(users))

	for _, u := range users {
		w := weightOf(u)
		if u.IsBlocked && spendingMap[u.ID] == 0 && netTransfersMap[u.ID] == 0 {
			continue // bloqueado sem nada a pagar ou receber: não aparece no rateio
		}
		userMap[u.ID] = u

		shareFraction := w / totalWeight
		sharePercentage := roundMoney(shareFraction * 100.0)
		totalPaid := roundMoney(spendingMap[u.ID])
		fairShare := roundMoney(totalSharedSpent * shareFraction)
		netTransfers := roundMoney(netTransfersMap[u.ID])
		currentBalance := roundMoney(totalPaid - fairShare + netTransfers)

		userBalances = append(userBalances, domain.UserBalanceDetail{
			UserID:          u.ID,
			UserName:        u.Name,
			SplitWeight:     w,
			SharePercentage: sharePercentage,
			TotalPaid:       totalPaid,
			FairShare:       fairShare,
			NetTransfers:    netTransfers,
			CurrentBalance:  currentBalance,
			PixKey:          u.PixKey,
			PixKeyType:      u.PixKeyType,
			PixCity:         u.PixCity,
		})
	}

	// Ordena moradores alfabeticamente para consistência
	sort.Slice(userBalances, func(i, j int) bool {
		return userBalances[i].UserName < userBalances[j].UserName
	})

	// 4. Executa algoritmo Greedy Min-Cash-Flow para calcular as transferências ótimas sugeridas
	suggestedTransfers := s.calculateMinCashFlow(userBalances, userMap)

	// 5. Reaproveita as transferências já carregadas em GetCumulativeData (ordem crescente -> 20 mais recentes)
	const maxRecent = 20
	recentCount := min(len(transfers), maxRecent)
	recentTransfers := make([]domain.SettlementTransfer, 0, recentCount)
	for i := len(transfers) - 1; i >= len(transfers)-recentCount; i-- {
		recentTransfers = append(recentTransfers, transfers[i])
	}

	return &domain.HouseholdBalanceView{
		TotalSharedSpent:   roundMoney(totalSharedSpent),
		UserBalances:       userBalances,
		SuggestedTransfers: suggestedTransfers,
		RecentTransfers:    recentTransfers,
	}, nil
}

type balanceNode struct {
	UserID   uuid.UUID
	UserName string
	Amount   float64
}

// calculateMinCashFlow calcula o menor conjunto de transferências diretas para liquidar os saldos
func (s *settlementService) calculateMinCashFlow(balances []domain.UserBalanceDetail, userMap map[uuid.UUID]domain.User) []domain.SuggestedTransfer {
	var debtors []balanceNode   // Saldo negativo (deve pagar)
	var creditors []balanceNode // Saldo positivo (deve receber)

	for _, b := range balances {
		if b.CurrentBalance < -0.009 {
			debtors = append(debtors, balanceNode{
				UserID:   b.UserID,
				UserName: b.UserName,
				Amount:   math.Abs(b.CurrentBalance),
			})
		} else if b.CurrentBalance > 0.009 {
			creditors = append(creditors, balanceNode{
				UserID:   b.UserID,
				UserName: b.UserName,
				Amount:   b.CurrentBalance,
			})
		}
	}

	var suggestions []domain.SuggestedTransfer

	// Loop guloso: combina o maior devedor com o maior credor
	for len(debtors) > 0 && len(creditors) > 0 {
		sort.Slice(debtors, func(i, j int) bool { return debtors[i].Amount > debtors[j].Amount })
		sort.Slice(creditors, func(i, j int) bool { return creditors[i].Amount > creditors[j].Amount })

		d := &debtors[0]
		c := &creditors[0]

		transferAmount := roundMoney(math.Min(d.Amount, c.Amount))
		if transferAmount > 0.009 {
			toUser := userMap[c.UserID]
			pixPayload := ""

			if strings.TrimSpace(toUser.PixKey) != "" {
				pixPayload = GeneratePixBRCode(BRCodeParams{
					PixKey:     toUser.PixKey,
					PixKeyType: toUser.PixKeyType,
					Name:       toUser.Name,
					City:       toUser.PixCity,
					Amount:     transferAmount,
					TxID:       "COMPRAS",
				})
			}

			suggestions = append(suggestions, domain.SuggestedTransfer{
				FromUserID:   d.UserID,
				FromUserName: d.UserName,
				ToUserID:     c.UserID,
				ToUserName:   c.UserName,
				Amount:       transferAmount,
				PixKey:       toUser.PixKey,
				PixKeyType:   toUser.PixKeyType,
				PixPayload:   pixPayload,
			})
		}

		d.Amount -= transferAmount
		c.Amount -= transferAmount

		if d.Amount < 0.009 {
			debtors = debtors[1:]
		}
		if c.Amount < 0.009 {
			creditors = creditors[1:]
		}
	}

	return suggestions
}

func (s *settlementService) CreateTransfer(ctx context.Context, req domain.CreateTransferRequest, operatorID *uuid.UUID) (*domain.SettlementTransfer, error) {
	if req.FromUserID == uuid.Nil || req.ToUserID == uuid.Nil {
		return nil, errors.New("identificadores de morador pagador e recebedor são obrigatórios")
	}
	if req.FromUserID == req.ToUserID {
		return nil, errors.New("morador pagador e recebedor não podem ser a mesma pessoa")
	}
	if req.Amount <= 0 {
		return nil, errors.New("valor da transferência deve ser maior que zero")
	}

	method := strings.ToUpper(strings.TrimSpace(req.PaymentMethod))
	if method == "" {
		method = "PIX"
	}

	transferredAt := time.Now()
	if rawDate := strings.TrimSpace(req.TransferredAt); rawDate != "" {
		parsed, ok := domain.ParseFlexibleDate(rawDate)
		if !ok {
			return nil, errors.New("data de transferência inválida: informe no formato YYYY-MM-DD ou RFC3339")
		}
		transferredAt = parsed
	}

	transfer := &domain.SettlementTransfer{
		ID:              uuid.New(),
		FromUserID:      req.FromUserID,
		ToUserID:        req.ToUserID,
		Amount:          roundMoney(req.Amount),
		TransferredAt:   transferredAt,
		PaymentMethod:   method,
		TxID:            strings.TrimSpace(req.TxID),
		Notes:           strings.TrimSpace(req.Notes),
		CreatedByUserID: operatorID,
		CreatedAt:       time.Now(),
	}

	if err := s.repo.CreateTransfer(ctx, transfer); err != nil {
		return nil, err
	}

	return transfer, nil
}

func (s *settlementService) ListRecentTransfers(ctx context.Context, limit int) ([]domain.SettlementTransfer, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListRecentTransfers(ctx, limit)
}

func (s *settlementService) UpdateUserSplitConfig(ctx context.Context, userID uuid.UUID, req domain.UpdateUserSplitConfigRequest) error {
	if userID == uuid.Nil {
		return errors.New("user_id inválido")
	}
	weight := req.SplitWeight
	if weight <= 0 {
		weight = 1.0
	}

	pixKeyType := strings.ToUpper(strings.TrimSpace(req.PixKeyType))
	if pixKeyType == "" {
		pixKeyType = "CPF"
	}

	city := strings.TrimSpace(req.PixCity)
	if city == "" {
		city = "SAO PAULO"
	}

	pixKey := strings.TrimSpace(req.PixKey)
	if len(pixKey) > maxPixKeyBytes {
		return errors.New("chave Pix excede o limite máximo de 77 caracteres")
	}

	return s.repo.UpdateUserSplitConfig(ctx, userID, pixKey, pixKeyType, city, weight)
}

func (s *settlementService) UpdatePurchaseShared(ctx context.Context, purchaseID uuid.UUID, isShared bool) error {
	if purchaseID == uuid.Nil {
		return errors.New("purchase_id inválido")
	}
	return s.repo.UpdatePurchaseShared(ctx, purchaseID, isShared)
}

func roundMoney(val float64) float64 {
	return math.Round(val*100) / 100
}
