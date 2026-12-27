package telegram

import (
	"context"
	"errors"
	"strings"
	"testing"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/google/uuid"
)

type fakeTelegramSender struct {
	sent         []tgbotapi.Chattable
	requests     []tgbotapi.Chattable
	failMarkdown bool
}

func (f *fakeTelegramSender) Send(c tgbotapi.Chattable) (tgbotapi.Message, error) {
	f.sent = append(f.sent, c)
	if f.failMarkdown {
		if msg, ok := c.(tgbotapi.MessageConfig); ok && msg.ParseMode == "Markdown" {
			return tgbotapi.Message{}, errors.New("Bad Request: can't parse entities")
		}
	}
	return tgbotapi.Message{}, nil
}

func (f *fakeTelegramSender) Request(c tgbotapi.Chattable) (*tgbotapi.APIResponse, error) {
	f.requests = append(f.requests, c)
	return &tgbotapi.APIResponse{Ok: true}, nil
}

type fakeBotUserService struct {
	ports.UserService
	byChat map[int64]*domain.User
	users  []domain.User
}

func (f *fakeBotUserService) FindByTelegramChatID(ctx context.Context, chatID int64) (*domain.User, error) {
	return f.byChat[chatID], nil
}

func (f *fakeBotUserService) ListUsers(ctx context.Context, householdID uuid.UUID) ([]domain.User, error) {
	return f.users, nil
}

type fakeBotPurchaseService struct {
	ports.PurchaseService
	purchases map[uuid.UUID]*domain.Purchase
	confirmed []uuid.UUID
	deleted   []uuid.UUID
}

func (f *fakeBotPurchaseService) GetPurchase(ctx context.Context, id uuid.UUID) (*domain.Purchase, error) {
	p, ok := f.purchases[id]
	if !ok {
		return nil, domain.ErrPurchaseNotFound
	}
	cp := *p
	return &cp, nil
}

func (f *fakeBotPurchaseService) ConfirmPurchase(ctx context.Context, p *domain.Purchase) (*domain.Purchase, error) {
	p.Status = domain.PurchaseStatusConfirmed
	f.purchases[p.ID] = p
	f.confirmed = append(f.confirmed, p.ID)
	return p, nil
}

func (f *fakeBotPurchaseService) DeletePurchase(ctx context.Context, id uuid.UUID) error {
	delete(f.purchases, id)
	f.deleted = append(f.deleted, id)
	return nil
}

type fakeBotPantryService struct {
	ports.PantryService
	updates map[uuid.UUID]domain.PantryItemStatus
}

func (f *fakeBotPantryService) UpdateItemStatus(ctx context.Context, id uuid.UUID, status domain.PantryItemStatus) error {
	if f.updates == nil {
		f.updates = make(map[uuid.UUID]domain.PantryItemStatus)
	}
	f.updates[id] = status
	return nil
}

func makeCallback(chatID int64, msgID int, data string) *tgbotapi.CallbackQuery {
	return &tgbotapi.CallbackQuery{
		ID:   "cb-1",
		Data: data,
		Message: &tgbotapi.Message{
			MessageID: msgID,
			Chat:      &tgbotapi.Chat{ID: chatID},
		},
	}
}

func TestHandleDraftCallback_ConfirmAndCancel(t *testing.T) {
	ctx := context.Background()
	chatID := int64(12345)
	user := &domain.User{ID: uuid.New(), Name: "João_Silva", Role: domain.UserRoleMember}

	draftID := uuid.New()
	confirmedID := uuid.New()
	prodID := uuid.New()

	purchaseSvc := &fakeBotPurchaseService{
		purchases: map[uuid.UUID]*domain.Purchase{
			draftID: {
				ID:          draftID,
				Status:      domain.PurchaseStatusDraft,
				TotalAmount: 42.50,
				Items: []domain.PurchaseItem{
					{
						RawDescription:       "CERVEJA_CORONA *EXTRA* [330ML]",
						Quantity:             2,
						PackageUnit:          "un",
						TotalPrice:           15.90,
						CanonicalProductID:   &prodID,
						CanonicalProductName: "CERVEJA_CORONA",
					},
				},
			},
			confirmedID: {
				ID:          confirmedID,
				Status:      domain.PurchaseStatusConfirmed,
				TotalAmount: 99.00,
			},
		},
	}

	sender := &fakeTelegramSender{}
	bot := &BotHandler{
		sender:          sender,
		userService:     &fakeBotUserService{byChat: map[int64]*domain.User{chatID: user}},
		purchaseService: purchaseSvc,
	}

	// 1. Ver todos deve escapar caracteres Markdown nos nomes dinâmicos
	bot.handleCallbackQuery(ctx, makeCallback(chatID, 10, "draft:view:"+draftID.String()))
	foundEscaped := false
	for _, s := range sender.sent {
		if msg, ok := s.(tgbotapi.MessageConfig); ok && strings.Contains(msg.Text, `CERVEJA\_CORONA \*EXTRA\* \[330ML]`) {
			foundEscaped = true
		}
	}
	if !foundEscaped {
		t.Fatalf("esperado escape de Markdown na lista de itens, enviadas: %+v", sender.sent)
	}

	// 2. Confirmar rascunho vincula ao morador e confirma
	bot.handleCallbackQuery(ctx, makeCallback(chatID, 10, "draft:confirm:"+draftID.String()))
	if len(purchaseSvc.confirmed) != 1 || purchaseSvc.confirmed[0] != draftID {
		t.Fatalf("esperado rascunho %s confirmado, obtido %v", draftID, purchaseSvc.confirmed)
	}
	if purchaseSvc.purchases[draftID].UserID != user.ID {
		t.Fatalf("esperado UserID=%s após confirmação, obtido %s", user.ID, purchaseSvc.purchases[draftID].UserID)
	}

	// 3. Cancelar compra já confirmada NÃO pode excluir
	bot.handleCallbackQuery(ctx, makeCallback(chatID, 11, "draft:cancel:"+confirmedID.String()))
	if len(purchaseSvc.deleted) != 0 {
		t.Fatalf("não deveria excluir compra já confirmada, excluiu %v", purchaseSvc.deleted)
	}

	// 4. Cancelar um rascunho válido exclui normalmente
	draftToCancel := uuid.New()
	purchaseSvc.purchases[draftToCancel] = &domain.Purchase{ID: draftToCancel, Status: domain.PurchaseStatusDraft}
	bot.handleCallbackQuery(ctx, makeCallback(chatID, 12, "draft:cancel:"+draftToCancel.String()))
	if len(purchaseSvc.deleted) != 1 || purchaseSvc.deleted[0] != draftToCancel {
		t.Fatalf("esperado exclusão do rascunho %s, obtido %v", draftToCancel, purchaseSvc.deleted)
	}
}

func TestHandlePantryCallback_PostponeAndEmpty(t *testing.T) {
	ctx := context.Background()
	chatID := int64(999)
	itemA := uuid.New()
	itemB := uuid.New()

	pantrySvc := &fakeBotPantryService{}
	sender := &fakeTelegramSender{}
	bot := &BotHandler{
		sender:        sender,
		pantryService: pantrySvc,
	}

	bot.handleCallbackQuery(ctx, makeCallback(chatID, 20, "pantry:postpone:"+itemA.String()))
	if pantrySvc.updates[itemA] != domain.PantryStatusInStock {
		t.Fatalf("esperado status IN_STOCK para postpone, obtido %s", pantrySvc.updates[itemA])
	}

	bot.handleCallbackQuery(ctx, makeCallback(chatID, 21, "pantry:empty:"+itemB.String()))
	if pantrySvc.updates[itemB] != domain.PantryStatusOutOfStock {
		t.Fatalf("esperado status OUT_OF_STOCK para empty, obtido %s", pantrySvc.updates[itemB])
	}
}

func TestSendPantryAlert_EscapesMarkdownAndFallsBackToPlainText(t *testing.T) {
	ctx := context.Background()
	chatID := int64(555)
	sender := &fakeTelegramSender{failMarkdown: true}
	bot := &BotHandler{
		sender: sender,
		userService: &fakeBotUserService{
			users: []domain.User{
				{ID: uuid.New(), Name: "Morador", TelegramChatID: &chatID},
			},
		},
	}

	err := bot.SendPantryAlert(ctx, domain.PantryAlertItem{
		PantryItemID:        uuid.New().String(),
		ProductName:         "CAFE_EXTRA*FORTE",
		DaysRemaining:       2,
		LowestPricePerUnit:  19.90,
		CheapestStoreName:   "MERCADO_[CENTRAL]",
		CheapestPackageInfo: "500g",
	})
	if err != nil {
		t.Fatalf("SendPantryAlert falhou: %v", err)
	}
	if len(sender.sent) != 2 {
		t.Fatalf("esperado 2 tentativas (Markdown + fallback texto puro), obtido %d", len(sender.sent))
	}
	first := sender.sent[0].(tgbotapi.MessageConfig)
	second := sender.sent[1].(tgbotapi.MessageConfig)
	if first.ParseMode != "Markdown" || !strings.Contains(first.Text, `CAFE\_EXTRA\*FORTE`) {
		t.Errorf("primeira tentativa deveria usar Markdown com escape, obtido mode=%q text=%q", first.ParseMode, first.Text)
	}
	if second.ParseMode != "" {
		t.Errorf("fallback deveria enviar sem ParseMode, obtido %q", second.ParseMode)
	}
}
