package services

import (
	"context"
	"math"
	"testing"

	"ComprasResidenciais/internal/core/domain"

	"github.com/google/uuid"
)

type mockSettlementRepo struct {
	users       []domain.User
	spendingMap map[uuid.UUID]float64
	transfers   []domain.SettlementTransfer
}

func (m *mockSettlementRepo) GetCumulativeData(ctx context.Context) ([]domain.User, map[uuid.UUID]float64, []domain.SettlementTransfer, error) {
	return m.users, m.spendingMap, m.transfers, nil
}

func (m *mockSettlementRepo) CreateTransfer(ctx context.Context, transfer *domain.SettlementTransfer) error {
	m.transfers = append(m.transfers, *transfer)
	return nil
}

func (m *mockSettlementRepo) ListRecentTransfers(ctx context.Context, limit int) ([]domain.SettlementTransfer, error) {
	return m.transfers, nil
}

func (m *mockSettlementRepo) UpdateUserSplitConfig(ctx context.Context, userID uuid.UUID, pixKey, pixKeyType, pixCity string, splitWeight float64) error {
	for i := range m.users {
		if m.users[i].ID == userID {
			m.users[i].PixKey = pixKey
			m.users[i].PixKeyType = pixKeyType
			m.users[i].PixCity = pixCity
			m.users[i].SplitWeight = splitWeight
			break
		}
	}
	return nil
}

func (m *mockSettlementRepo) UpdatePurchaseShared(ctx context.Context, purchaseID uuid.UUID, isShared bool) error {
	return nil
}

func TestSettlementService_TwoUsersBasic(t *testing.T) {
	userA := domain.User{
		ID:          uuid.New(),
		Name:        "Morador A",
		SplitWeight: 1.0,
		PixKey:      "moradorA@banco.com",
		PixKeyType:  "EMAIL",
		PixCity:     "SAO PAULO",
	}
	userB := domain.User{
		ID:          uuid.New(),
		Name:        "Morador B",
		SplitWeight: 1.0,
	}

	repo := &mockSettlementRepo{
		users: []domain.User{userA, userB},
		spendingMap: map[uuid.UUID]float64{
			userA.ID: 600.0,
			userB.ID: 200.0,
		},
		transfers: []domain.SettlementTransfer{},
	}

	svc := NewSettlementService(repo)
	balance, err := svc.GetHouseholdBalance(context.Background())
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	if balance.TotalSharedSpent != 800.0 {
		t.Errorf("esperado total gasto 800, obtido %.2f", balance.TotalSharedSpent)
	}

	if len(balance.SuggestedTransfers) != 1 {
		t.Fatalf("esperado 1 transferência sugerida, obtido %d", len(balance.SuggestedTransfers))
	}

	st := balance.SuggestedTransfers[0]
	if st.FromUserID != userB.ID {
		t.Errorf("devedor deveria ser Morador B")
	}
	if st.ToUserID != userA.ID {
		t.Errorf("credor deveria ser Morador A")
	}
	if st.Amount != 200.0 {
		t.Errorf("valor da transferência deveria ser 200.0, obtido %.2f", st.Amount)
	}
	if st.PixPayload == "" {
		t.Errorf("deve ter gerado o payload Pix Copia e Cola para Morador A")
	}

	// Agora Morador B registra que pagou os 200 para Morador A
	_, err = svc.CreateTransfer(context.Background(), domain.CreateTransferRequest{
		FromUserID:    userB.ID,
		ToUserID:      userA.ID,
		Amount:        200.0,
		PaymentMethod: "PIX",
		TxID:          "COMPRAS",
	}, nil)
	if err != nil {
		t.Fatalf("erro ao registrar transferência: %v", err)
	}

	// Recalcula o balanço após o pagamento
	balanceAfter, err := svc.GetHouseholdBalance(context.Background())
	if err != nil {
		t.Fatalf("erro ao recalcular: %v", err)
	}

	if len(balanceAfter.SuggestedTransfers) != 0 {
		t.Errorf("após liquidação de 200, não deve haver transferências sugeridas, obtido %d", len(balanceAfter.SuggestedTransfers))
	}

	for _, ub := range balanceAfter.UserBalances {
		if math.Abs(ub.CurrentBalance) > 0.01 {
			t.Errorf("saldo do usuário %s deveria ser 0, obtido %.2f", ub.UserName, ub.CurrentBalance)
		}
	}
}

func TestSettlementService_WeightedSplit(t *testing.T) {
	// Morador A tem peso 60%, Morador B tem peso 40%
	userA := domain.User{
		ID:          uuid.New(),
		Name:        "Morador A",
		SplitWeight: 6.0,
		PixKey:      "moradorA@banco.com",
	}
	userB := domain.User{
		ID:          uuid.New(),
		Name:        "Morador B",
		SplitWeight: 4.0,
	}

	// Total gasto compartilhado = R$ 1.000,00
	// Morador A pagou R$ 1.000,00. Morador B pagou R$ 0,00.
	// Cota justa: A = 600 (60%), B = 400 (40%)
	// Saldo: A = +400, B = -400. B deve pagar 400 para A.
	repo := &mockSettlementRepo{
		users: []domain.User{userA, userB},
		spendingMap: map[uuid.UUID]float64{
			userA.ID: 1000.0,
			userB.ID: 0.0,
		},
		transfers: []domain.SettlementTransfer{},
	}

	svc := NewSettlementService(repo)
	balance, err := svc.GetHouseholdBalance(context.Background())
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	if len(balance.SuggestedTransfers) != 1 {
		t.Fatalf("esperado 1 transferência sugerida, obtido %d", len(balance.SuggestedTransfers))
	}

	st := balance.SuggestedTransfers[0]
	if st.Amount != 400.0 {
		t.Errorf("esperado transferência de R$ 400,00, obtido %.2f", st.Amount)
	}
}

// Morador bloqueado (ex.: "excluído" com histórico) não divide os gastos, mas o que pagou continua valendo:
// os saldos precisam somar zero e os ativos devem pagar a ele.
func TestSettlementService_BlockedUserKeepsPaidAmount(t *testing.T) {
	userA := domain.User{ID: uuid.New(), Name: "A", SplitWeight: 1}
	userB := domain.User{ID: uuid.New(), Name: "B", SplitWeight: 1}
	userC := domain.User{ID: uuid.New(), Name: "C", SplitWeight: 1, IsBlocked: true}
	idle := domain.User{ID: uuid.New(), Name: "D", SplitWeight: 1, IsBlocked: true} // bloqueado sem movimento

	repo := &mockSettlementRepo{
		users:       []domain.User{userA, userB, userC, idle},
		spendingMap: map[uuid.UUID]float64{userC.ID: 300},
	}

	balance, err := NewSettlementService(repo).GetHouseholdBalance(context.Background())
	if err != nil {
		t.Fatalf("erro inesperado: %v", err)
	}

	sum := 0.0
	byID := map[uuid.UUID]domain.UserBalanceDetail{}
	for _, ub := range balance.UserBalances {
		sum += ub.CurrentBalance
		byID[ub.UserID] = ub
	}
	if math.Abs(sum) > 0.01 {
		t.Errorf("saldos devem somar 0, somaram %.2f", sum)
	}
	if _, ok := byID[idle.ID]; ok {
		t.Errorf("bloqueado sem movimento não deveria aparecer no rateio")
	}
	if byID[userC.ID].CurrentBalance != 300 || byID[userA.ID].CurrentBalance != -150 || byID[userB.ID].CurrentBalance != -150 {
		t.Errorf("saldos errados: A=%.2f B=%.2f C=%.2f", byID[userA.ID].CurrentBalance, byID[userB.ID].CurrentBalance, byID[userC.ID].CurrentBalance)
	}
	if len(balance.SuggestedTransfers) != 2 {
		t.Errorf("esperado 2 Pix sugeridos para C, obtido %d", len(balance.SuggestedTransfers))
	}
}
