package telegram

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
	"github.com/google/uuid"
)

var fiscalKeyRegex = regexp.MustCompile(`^[0-9]{44}$`)

// telegramSender abstrai o envio de mensagens do BotAPI para permitir testes unitários sem rede.
type telegramSender interface {
	Send(c tgbotapi.Chattable) (tgbotapi.Message, error)
	Request(c tgbotapi.Chattable) (*tgbotapi.APIResponse, error)
}

// telegramMarkdownEscaper escapa os caracteres especiais do Markdown v1 do Telegram
// em textos dinâmicos (nomes de produtos, lojas, moradores, transcrições).
var telegramMarkdownEscaper = strings.NewReplacer(
	`\`, `\\`,
	`_`, `\_`,
	`*`, `\*`,
	"`", "\\`",
	`[`, `\[`,
)

func escapeTelegramMarkdown(s string) string {
	return telegramMarkdownEscaper.Replace(s)
}

// BotHandler gerencia a interação do bot do Telegram com os serviços da aplicação
type BotHandler struct {
	bot               *tgbotapi.BotAPI
	sender            telegramSender
	purchaseService   ports.PurchaseService
	userService       ports.UserService
	analyticsService  ports.AnalyticsService
	pantryService     ports.PantryService
	settlementService ports.SettlementService
	httpClient        *http.Client
	pendingDrafts     sync.Map // chave: chatID (int64), valor: *domain.Purchase
}

// SetPantryService configura o serviço de despensa inteligente para interação com o bot
func (b *BotHandler) SetPantryService(ps ports.PantryService) {
	b.pantryService = ps
}

// SetSettlementService configura o serviço de rateio e conciliação Pix para interação com o bot
func (b *BotHandler) SetSettlementService(ss ports.SettlementService) {
	b.settlementService = ss
}

// NewBotHandler cria uma nova instância do adaptador do Telegram
func NewBotHandler(
	token string,
	purchaseService ports.PurchaseService,
	userService ports.UserService,
	analyticsService ports.AnalyticsService,
) (*BotHandler, error) {
	if strings.TrimSpace(token) == "" {
		return nil, errors.New("telegram bot token is required")
	}

	// Transporte HTTP resiliente: desativa HTTP/2 forçado para evitar cancelamento de conexão (WSAECONNRESET) no Windows
	// IdleConnTimeout reduzido para 10s para acompanhar o fechamento de sockets ociosos pelos servidores da api.telegram.org
	customTransport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   15 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          50,
		MaxIdleConnsPerHost:   10,
		IdleConnTimeout:       10 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 45 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     false,
	}

	httpClient := &http.Client{
		Timeout:   60 * time.Second, // Long-polling seguro
		Transport: customTransport,
	}

	// Loop de retentativa para acomodar instabilidades temporárias de rede ao iniciar
	var bot *tgbotapi.BotAPI
	var lastErr error
	for attempt := 1; attempt <= 4; attempt++ {
		bot, lastErr = tgbotapi.NewBotAPIWithClient(token, tgbotapi.APIEndpoint, httpClient)
		if lastErr == nil {
			break
		}
		log.Printf("[Telegram Bot] Tentativa %d/4 de conexão falhou (%v). Retentando em 2 segundos...", attempt, lastErr)
		time.Sleep(2 * time.Second)
	}
	if lastErr != nil {
		return nil, fmt.Errorf("failed to initialize telegram bot after retries: %w", lastErr)
	}

	return &BotHandler{
		bot:              bot,
		sender:           bot,
		purchaseService:  purchaseService,
		userService:      userService,
		analyticsService: analyticsService,
		httpClient:       httpClient,
	}, nil
}

// Start inicia o loop de Long Polling do bot escutando atualizações até o cancelamento do context
func (b *BotHandler) Start(ctx context.Context) error {
	log.Printf("[Telegram Bot] Conectado com sucesso como @%s", b.bot.Self.UserName)

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 20

	updates := b.bot.GetUpdatesChan(u)

	for {
		select {
		case <-ctx.Done():
			log.Println("[Telegram Bot] Encerrando serviço de polling do Telegram...")
			b.bot.StopReceivingUpdates()
			return nil
		case update, ok := <-updates:
			if !ok {
				return nil
			}
			go b.handleUpdate(ctx, update)
		}
	}
}

func (b *BotHandler) handleUpdate(ctx context.Context, update tgbotapi.Update) {
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[Telegram Bot] Recovered from panic: %v", r)
		}
	}()

	// 1. Tratamento de Callbacks de Botões Inline
	if update.CallbackQuery != nil {
		b.handleCallbackQuery(ctx, update.CallbackQuery)
		return
	}

	// 2. Mensagens comuns
	if update.Message == nil {
		return
	}

	chatID := update.Message.Chat.ID
	userName := update.Message.From.UserName

	// 2.1 Comandos Slash
	if update.Message.IsCommand() {
		switch update.Message.Command() {
		case "start":
			b.handleStart(chatID, userName)
		case "vincular":
			b.handleLink(ctx, chatID, userName, update.Message.CommandArguments())
		case "status":
			b.handleStatus(ctx, chatID)
		case "resumo", "rateio", "splitwise", "pix":
			// Dados financeiros da casa: só para chats vinculados a um morador ativo
			if user, err := b.userService.FindByTelegramChatID(ctx, chatID); err != nil || user == nil || user.IsBlocked {
				b.reply(chatID, "⚠️ Conta não vinculada. Envie /vincular <codigo>.")
				return
			}
			if update.Message.Command() == "resumo" {
				b.handleSummary(ctx, chatID)
			} else {
				b.handleSettlement(ctx, chatID)
			}
		case "ajuda", "help":
			b.handleHelp(chatID)
		default:
			b.reply(chatID, "Comando não reconhecido. Use /ajuda para ver as opções disponíveis.")
		}
		return
	}

	// 2.2 Verificação de Autenticação / Vinculação para operações de dados
	user, err := b.userService.FindByTelegramChatID(ctx, chatID)
	if err != nil || user == nil {
		msg := "⚠️ Sua conta do Telegram ainda não está vinculada ao **Pechincha**.\n\n" +
			"Para vincular:\n" +
			"1. Acesse o sistema web na aba **Moradores**\n" +
			"2. Clique em **Conectar Telegram** no seu usuário\n" +
			"3. Copie o código de 8 caracteres e envie aqui:\n" +
			"`/vincular <codigo>` (ex: `/vincular K7QX2M4D`)"
		b.replyMarkdown(chatID, msg)
		return
	}

	// 2.3 Tratamento de Fotos (Nota Fiscal / Cupom)
	if len(update.Message.Photo) > 0 {
		b.handlePhoto(ctx, chatID, user, update.Message.Photo)
		return
	}

	// 2.4 Tratamento de Documentos (PDF de Cupom Fiscal)
	if update.Message.Document != nil {
		b.handleDocument(ctx, chatID, user, update.Message.Document)
		return
	}

	// 2.5 Tratamento de Mensagem de Voz / Áudio (Intenção de compras por voz)
	if update.Message.Voice != nil {
		b.handleVoice(ctx, chatID, user, update.Message.Voice.FileID, "audio/ogg")
		return
	}
	if update.Message.Audio != nil {
		mime := update.Message.Audio.MimeType
		if mime == "" {
			mime = "audio/mpeg"
		}
		b.handleVoice(ctx, chatID, user, update.Message.Audio.FileID, mime)
		return
	}

	// 2.6 Tratamento de Texto: Chave de Acesso Fiscal (44 dígitos)
	trimmedText := strings.TrimSpace(update.Message.Text)
	if fiscalKeyRegex.MatchString(trimmedText) {
		b.handleFiscalKey(ctx, chatID, user, trimmedText)
		return
	}

	// Se não for nenhum dos formatos suportados
	b.reply(chatID, "Recebi sua mensagem! Para cadastrar compras, envie uma foto da nota fiscal, um PDF, a chave de 44 dígitos ou um áudio de voz descrevendo o que comprou.")
}

func (b *BotHandler) handleStart(chatID int64, username string) {
	msg := fmt.Sprintf("Olá, @%s! 👋\n\nSou o assistente do *Pechincha* — inteligência de compras e economia da casa.\n\n"+
		"Posso te ajudar a registrar gastos rapidamente:\n"+
		"📸 Envie uma *foto* da nota fiscal ou cupom\n"+
		"📄 Envie um arquivo *PDF* de cupom fiscal\n"+
		"🎙️ Envie um *áudio de voz* (ex: _\"Comprei 2 quilos de carne por 50 reais\"_)\n"+
		"🔢 Envie a *chave de acesso de 44 dígitos*\n\n"+
		"Para começar, vincule sua conta com `/vincular <código>` gerado na aba Moradores do sistema.", escapeTelegramMarkdown(username))
	b.replyMarkdown(chatID, msg)
}

func (b *BotHandler) handleLink(ctx context.Context, chatID int64, username string, args string) {
	token := strings.TrimSpace(args)
	if token == "" {
		b.reply(chatID, "Por favor informe o código de 8 caracteres. Exemplo: /vincular K7QX2M4D")
		return
	}

	user, err := b.userService.LinkTelegramByToken(ctx, token, chatID, username)
	if err != nil {
		b.reply(chatID, "❌ Código inválido ou expirado. Gere um novo código na aba Moradores do sistema web.")
		return
	}

	b.reply(chatID, fmt.Sprintf("✅ Sucesso! O Telegram foi vinculado ao morador: %s.", user.Name))
}

func (b *BotHandler) handleStatus(ctx context.Context, chatID int64) {
	user, err := b.userService.FindByTelegramChatID(ctx, chatID)
	if err != nil || user == nil {
		b.reply(chatID, "⚠️ Conta não vinculada. Envie /vincular <codigo>.")
		return
	}

	msg := fmt.Sprintf("👤 *Status da Conta*\n\n"+
		"• Morador: *%s*\n"+
		"• Perfil: *%s*\n"+
		"• Telegram ID: `%d`\n"+
		"• Status: Conectado e pronto para registrar compras!",
		escapeTelegramMarkdown(user.Name), escapeTelegramMarkdown(user.Role), chatID)
	b.replyMarkdown(chatID, msg)
}

func (b *BotHandler) handleSummary(ctx context.Context, chatID int64) {
	summary, err := b.analyticsService.GetGlobalSummary(ctx, time.Now())
	if err != nil {
		b.reply(chatID, "❌ Não foi possível carregar o resumo financeiro no momento.")
		return
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("📊 **Resumo de Gastos do Mês**\n\n"))
	sb.WriteString(fmt.Sprintf("💰 Total Acumulado: **R$ %.2f**\n\n", summary.CurrentMonthTotal))

	if len(summary.SpendingByUser) > 0 {
		sb.WriteString("👥 **Gastos por Morador:**\n")
		for userName, totalSpent := range summary.SpendingByUser {
			percentage := 0.0
			if summary.CurrentMonthTotal > 0 {
				percentage = (totalSpent / summary.CurrentMonthTotal) * 100
			}
			sb.WriteString(fmt.Sprintf("• %s: R$ %.2f (%.1f%%)\n", escapeTelegramMarkdown(userName), totalSpent, percentage))
		}
		sb.WriteString("\n")
	}

	if len(summary.TopStores) > 0 {
		sb.WriteString("🛒 *Top Mercados:*\n")
		for i, s := range summary.TopStores {
			if i >= 3 {
				break
			}
			sb.WriteString(fmt.Sprintf("• %s: R$ %.2f\n", escapeTelegramMarkdown(s.StoreName), s.TotalSpent))
		}
	}

	b.replyMarkdown(chatID, sb.String())
}

func (b *BotHandler) handleHelp(chatID int64) {
	msg := "📖 **Comandos Disponíveis:**\n\n" +
		"/start - Apresentação inicial\n" +
		"/vincular <código> - Conectar sua conta do sistema\n" +
		"/status - Ver morador atualmente conectado\n" +
		"/resumo - Exibir gastos e estatísticas do mês\n" +
		"/rateio - Ver balanço de rateio (SplitWise) e Pix\n" +
		"/ajuda - Mostra esta mensagem de ajuda\n\n" +
		"Para enviar notas fiscais, basta mandar a foto, PDF, chave de 44 dígitos ou gravar um áudio!"
	b.replyMarkdown(chatID, msg)
}

func (b *BotHandler) handleSettlement(ctx context.Context, chatID int64) {
	if b.settlementService == nil {
		b.reply(chatID, "❌ Módulo de rateio não configurado no momento.")
		return
	}

	balance, err := b.settlementService.GetHouseholdBalance(ctx)
	if err != nil {
		b.reply(chatID, "❌ Não foi possível calcular o balanço de rateio no momento.")
		return
	}

	var sb strings.Builder
	sb.WriteString("💰 **Rateio Residencial (\"SplitWise\")**\n\n")
	sb.WriteString(fmt.Sprintf("🛒 Total Compartilhado: **R$ %.2f**\n\n", balance.TotalSharedSpent))

	sb.WriteString("👥 **Balanço dos Moradores:**\n")
	for _, ub := range balance.UserBalances {
		statusIcon := "🟢"
		statusDesc := fmt.Sprintf("+R$ %.2f (a receber)", ub.CurrentBalance)
		if ub.CurrentBalance < -0.009 {
			statusIcon = "🔴"
			statusDesc = fmt.Sprintf("-R$ %.2f (a pagar)", math.Abs(ub.CurrentBalance))
		} else if math.Abs(ub.CurrentBalance) <= 0.009 {
			statusIcon = "⚪"
			statusDesc = "R$ 0,00 (quitado)"
		}

		sb.WriteString(fmt.Sprintf("%s *%s* (%.0f%%)\n", statusIcon, escapeTelegramMarkdown(ub.UserName), ub.SharePercentage))
		sb.WriteString(fmt.Sprintf("   • Pagou em compras: R$ %.2f\n", ub.TotalPaid))
		sb.WriteString(fmt.Sprintf("   • Cota justa devida: R$ %.2f\n", ub.FairShare))
		sb.WriteString(fmt.Sprintf("   • Saldo: *%s*\n\n", statusDesc))
	}

	if len(balance.SuggestedTransfers) == 0 {
		sb.WriteString("✨ *Contas equilibradas!* Nenhuma transferência pendente na casa.")
		b.replyMarkdown(chatID, sb.String())
		return
	}

	sb.WriteString("💸 *Transferências Recomendadas:*\n")
	for _, st := range balance.SuggestedTransfers {
		sb.WriteString(fmt.Sprintf("👉 *%s* deve transferir *R$ %.2f* para *%s*\n",
			escapeTelegramMarkdown(st.FromUserName), st.Amount, escapeTelegramMarkdown(st.ToUserName)))
		if st.PixPayload != "" {
			sb.WriteString("📱 *Pix Copia e Cola:*\n")
			sb.WriteString(fmt.Sprintf("`%s`\n", st.PixPayload))
		} else if strings.TrimSpace(st.PixKey) != "" {
			sb.WriteString(fmt.Sprintf("🔑 Chave Pix (%s): `%s`\n", escapeTelegramMarkdown(st.PixKeyType), st.PixKey))
		}
		sb.WriteString("\n")
	}

	b.replyMarkdown(chatID, sb.String())
}

func (b *BotHandler) attachTelegramDraftMetadata(ctx context.Context, purchase *domain.Purchase, userID uuid.UUID) *domain.Purchase {
	if purchase == nil {
		return nil
	}
	purchase.UserID = userID
	purchase.Origin = domain.PurchaseOriginTelegram
	updated, err := b.purchaseService.UpdateDraftMetadata(ctx, purchase.ID, userID, domain.PurchaseOriginTelegram)
	if err != nil {
		log.Printf("[Telegram Bot] Aviso: falha ao persistir user_id/origin no rascunho %s: %v", purchase.ID, err)
		return purchase
	}
	return updated
}

func (b *BotHandler) handlePhoto(ctx context.Context, chatID int64, user *domain.User, photos []tgbotapi.PhotoSize) {
	b.reply(chatID, "⏳ Processando imagem da nota fiscal com Inteligência Artificial...")

	bestPhoto := photos[len(photos)-1]
	fileBytes, err := b.downloadFile(bestPhoto.FileID)
	if err != nil {
		log.Printf("[Telegram Bot] Erro ao baixar foto: %v", err)
		b.reply(chatID, fmt.Sprintf("❌ Erro ao baixar foto: %v", err))
		return
	}

	purchase, err := b.purchaseService.ProcessReceiptFile(ctx, fileBytes, "image/jpeg")
	if errors.Is(err, domain.ErrDuplicateFiscalKey) {
		b.reply(chatID, "ℹ️ Esta nota fiscal já foi registrada. Nada foi lançado de novo.")
		return
	}
	if err != nil {
		log.Printf("[Telegram Bot] Erro ao processar nota via Gemini: %v", err)
		b.reply(chatID, "❌ Não foi possível reconhecer os itens da nota. Verifique se a foto está nítida e bem iluminada.")
		return
	}

	purchase = b.attachTelegramDraftMetadata(ctx, purchase, user.ID)
	b.sendPurchasePreview(chatID, purchase)
}

func (b *BotHandler) handleDocument(ctx context.Context, chatID int64, user *domain.User, doc *tgbotapi.Document) {
	mime := doc.MimeType
	if !strings.HasPrefix(mime, "image/") && mime != "application/pdf" {
		b.reply(chatID, "⚠️ Por favor envie notas fiscais em formato PDF ou imagens (JPG/PNG).")
		return
	}

	b.reply(chatID, "⏳ Analisando documento fiscal...")

	fileBytes, err := b.downloadFile(doc.FileID)
	if err != nil {
		log.Printf("[Telegram Bot] Erro ao baixar documento: %v", err)
		b.reply(chatID, fmt.Sprintf("❌ Erro ao baixar arquivo: %v", err))
		return
	}

	purchase, err := b.purchaseService.ProcessReceiptFile(ctx, fileBytes, mime)
	if errors.Is(err, domain.ErrDuplicateFiscalKey) {
		b.reply(chatID, "ℹ️ Esta nota fiscal já foi registrada. Nada foi lançado de novo.")
		return
	}
	if err != nil {
		log.Printf("[Telegram Bot] Erro ao processar documento: %v", err)
		b.reply(chatID, "❌ Não foi possível extrair os dados do documento. Certifique-se de que é um cupom legível.")
		return
	}

	purchase = b.attachTelegramDraftMetadata(ctx, purchase, user.ID)
	b.sendPurchasePreview(chatID, purchase)
}

func (b *BotHandler) handleVoice(ctx context.Context, chatID int64, user *domain.User, fileID string, mimeType string) {
	b.reply(chatID, "🎙️ Ouvindo e processando seu áudio...")

	fileBytes, err := b.downloadFile(fileID)
	if err != nil {
		log.Printf("[Telegram Bot] Erro ao baixar áudio (%s): %v", fileID, err)
		b.reply(chatID, fmt.Sprintf("❌ Erro ao baixar áudio do Telegram: %v", err))
		return
	}

	purchase, intent, err := b.purchaseService.ProcessAudioPurchase(ctx, fileBytes, mimeType)
	if err != nil {
		log.Printf("[Telegram Bot] Erro ao processar áudio: %v", err)
		b.reply(chatID, fmt.Sprintf("❌ Não consegui processar o áudio com IA: %v", err))
		return
	}

	if intent == nil {
		b.reply(chatID, "Não foi possível interpretar o áudio.")
		return
	}

	switch intent.Intent {
	case domain.AudioIntentPurchase:
		if purchase == nil || len(purchase.Items) == 0 {
			b.reply(chatID, "Identifiquei que era uma compra, mas não compreendi os produtos específicos. Tente dizer: 'Comprei 2kg de carne por 50 reais'.")
			return
		}

		purchase = b.attachTelegramDraftMetadata(ctx, purchase, user.ID)
		msg := fmt.Sprintf("📝 *Áudio Interpretado:*\n_\"%s\"_\n\n", escapeTelegramMarkdown(intent.Transcript))
		b.replyMarkdown(chatID, msg)
		b.sendPurchasePreview(chatID, purchase)

	case domain.AudioIntentShoppingList:
		var sb strings.Builder
		sb.WriteString("📋 *Itens identificados para a Lista de Compras:*\n\n")
		for _, it := range intent.ShoppingListItems {
			sb.WriteString(fmt.Sprintf("• %s\n", escapeTelegramMarkdown(it)))
		}
		sb.WriteString("\n_Dica: Acesse a lista no sistema web para conferir os itens salvos._")
		b.replyMarkdown(chatID, sb.String())

	default:
		b.reply(chatID, fmt.Sprintf("Ouvi seu áudio: \"%s\", mas não identifiquei intenção de compras. Você pode dizer compras realizadas ou itens que precisa comprar.", intent.Transcript))
	}
}

func (b *BotHandler) handleFiscalKey(ctx context.Context, chatID int64, user *domain.User, key string) {
	b.reply(chatID, fmt.Sprintf("🔎 Consultando nota com chave de acesso `%s`...", key))

	purchase, err := b.purchaseService.ProcessFiscalKey(ctx, key)
	if err != nil {
		log.Printf("[Telegram Bot] Erro ao consultar chave fiscal: %v", err)
		b.reply(chatID, fmt.Sprintf("❌ Erro ao consultar nota fiscal: %v", err))
		return
	}

	purchase = b.attachTelegramDraftMetadata(ctx, purchase, user.ID)
	b.sendPurchasePreview(chatID, purchase)
}

func (b *BotHandler) sendPurchasePreview(chatID int64, purchase *domain.Purchase) {
	b.pendingDrafts.Store(chatID, purchase)

	matchedCount := 0
	for _, it := range purchase.Items {
		if it.CanonicalProductID != nil {
			matchedCount++
		}
	}

	var sb strings.Builder
	sb.WriteString("🧾 *Nota Fiscal Identificada (Rascunho)*\n\n")
	sb.WriteString(fmt.Sprintf("📅 Data: *%s*\n", purchase.PurchasedAt.Format("02/01/2006 15:04")))
	sb.WriteString(fmt.Sprintf("💰 Total: *R$ %.2f*\n", purchase.TotalAmount))
	sb.WriteString(fmt.Sprintf("🔎 Catálogo: *%d* vinculado(s) | *%d* novo(s)\n\n", matchedCount, len(purchase.Items)-matchedCount))

	sb.WriteString(fmt.Sprintf("📦 *Itens (%d):*\n", len(purchase.Items)))
	limit := 5
	if len(purchase.Items) < limit {
		limit = len(purchase.Items)
	}
	for i := 0; i < limit; i++ {
		it := purchase.Items[i]
		unit := it.PackageUnit
		if unit == "" {
			unit = "un"
		}
		badge := "🆕"
		if it.CanonicalProductID != nil {
			badge = "🔗"
		}
		sb.WriteString(fmt.Sprintf("%s %s (x%.1f %s) - R$ %.2f\n",
			badge, escapeTelegramMarkdown(it.RawDescription), it.Quantity, escapeTelegramMarkdown(unit), it.TotalPrice))
	}
	if len(purchase.Items) > limit {
		sb.WriteString(fmt.Sprintf("... e mais %d item(ns).\n", len(purchase.Items)-limit))
	}

	sb.WriteString("\n_A nota foi salva como rascunho. Escolha se deseja revisar no site ou confirmar agora:_")

	idStr := purchase.ID.String()
	saveDraftBtn := tgbotapi.NewInlineKeyboardButtonData("📝 Salvar em Rascunho (revisar no site)", "draft:save:"+idStr)
	confirmBtn := tgbotapi.NewInlineKeyboardButtonData("✅ Confirmar Agora", "draft:confirm:"+idStr)
	viewAllBtn := tgbotapi.NewInlineKeyboardButtonData("🔍 Ver Todos", "draft:view:"+idStr)
	cancelBtn := tgbotapi.NewInlineKeyboardButtonData("❌ Cancelar", "draft:cancel:"+idStr)

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(saveDraftBtn),
		tgbotapi.NewInlineKeyboardRow(confirmBtn),
		tgbotapi.NewInlineKeyboardRow(viewAllBtn, cancelBtn),
	)

	msg := tgbotapi.NewMessage(chatID, sb.String())
	msg.ParseMode = "Markdown"
	msg.ReplyMarkup = keyboard

	b.sendMarkdownMessage(msg)
}

func (b *BotHandler) handleCallbackQuery(ctx context.Context, query *tgbotapi.CallbackQuery) {
	chatID := query.Message.Chat.ID
	data := query.Data

	callback := tgbotapi.NewCallback(query.ID, "")
	b.request(callback)

	// Tratamento de callbacks da Despensa Inteligente
	if strings.HasPrefix(data, "pantry:") {
		b.handlePantryCallback(ctx, query)
		return
	}

	// Tratamento de callbacks persistentes de rascunho (draft:<action>:<purchaseID>)
	if strings.HasPrefix(data, "draft:") {
		b.handleDraftCallback(ctx, query)
		return
	}

	// Fallback legado para mensagens antigas em memória
	val, ok := b.pendingDrafts.Load(chatID)
	if !ok || val == nil {
		b.reply(chatID, "⚠️ Não há nenhuma compra pendente de confirmação no momento.")
		return
	}
	draft := val.(*domain.Purchase)

	switch data {
	case "confirm_purchase":
		b.confirmDraftAction(ctx, chatID, query.Message.MessageID, draft.ID)

	case "view_items":
		b.sendAllDraftItems(chatID, draft)

	case "cancel_purchase":
		b.cancelDraftAction(ctx, chatID, query.Message.MessageID, draft.ID)
	}
}

func (b *BotHandler) handleDraftCallback(ctx context.Context, query *tgbotapi.CallbackQuery) {
	chatID := query.Message.Chat.ID
	parts := strings.SplitN(query.Data, ":", 3)
	if len(parts) < 3 {
		b.reply(chatID, "⚠️ Ação de rascunho inválida.")
		return
	}

	action := parts[1]
	purchaseID, err := uuid.Parse(parts[2])
	if err != nil {
		b.reply(chatID, "⚠️ Identificador de compra inválido.")
		return
	}

	switch action {
	case "save":
		draft, err := b.purchaseService.GetPurchase(ctx, purchaseID)
		if err != nil || draft == nil {
			b.reply(chatID, "⚠️ Este rascunho não foi encontrado ou já foi removido.")
			return
		}
		if draft.Status == domain.PurchaseStatusConfirmed {
			b.clearInlineKeyboard(chatID, query.Message.MessageID)
			b.reply(chatID, "ℹ️ Esta compra já foi confirmada anteriormente.")
			return
		}

		b.pendingDrafts.Delete(chatID)
		b.clearInlineKeyboard(chatID, query.Message.MessageID)
		b.replyMarkdown(chatID, "📝 *Nota mantida em Rascunho!*\nAcesse o sistema web na aba *Compras → Rascunhos* para revisar os itens, vincular produtos do catálogo e confirmar depois.")

	case "confirm":
		b.confirmDraftAction(ctx, chatID, query.Message.MessageID, purchaseID)

	case "view":
		draft, err := b.purchaseService.GetPurchase(ctx, purchaseID)
		if err != nil || draft == nil {
			b.reply(chatID, "⚠️ Rascunho não encontrado no sistema.")
			return
		}
		b.sendAllDraftItems(chatID, draft)

	case "cancel":
		b.cancelDraftAction(ctx, chatID, query.Message.MessageID, purchaseID)
	}
}

func (b *BotHandler) confirmDraftAction(ctx context.Context, chatID int64, messageID int, purchaseID uuid.UUID) {
	user, err := b.userService.FindByTelegramChatID(ctx, chatID)
	if err != nil || user == nil {
		b.reply(chatID, "❌ Usuário não autenticado.")
		return
	}

	draft, err := b.purchaseService.GetPurchase(ctx, purchaseID)
	if err != nil || draft == nil {
		b.reply(chatID, "⚠️ Este rascunho não foi encontrado ou já foi removido.")
		return
	}
	if draft.Status == domain.PurchaseStatusConfirmed {
		b.clearInlineKeyboard(chatID, messageID)
		b.reply(chatID, "ℹ️ Esta compra já foi confirmada anteriormente.")
		return
	}

	draft.UserID = user.ID
	confirmed, err := b.purchaseService.ConfirmPurchase(ctx, draft)
	if err != nil {
		log.Printf("[Telegram Bot] Falha ao confirmar compra %s: %v", purchaseID, err)
		b.reply(chatID, fmt.Sprintf("❌ Erro ao salvar compra no sistema: %v", err))
		return
	}

	b.pendingDrafts.Delete(chatID)
	b.clearInlineKeyboard(chatID, messageID)
	b.reply(chatID, fmt.Sprintf("🎉 Compra confirmada e salva com sucesso! (Total R$ %.2f)", confirmed.TotalAmount))
}

func (b *BotHandler) cancelDraftAction(ctx context.Context, chatID int64, messageID int, purchaseID uuid.UUID) {
	// Botão antigo não pode apagar uma compra que já foi confirmada (pelo site, por exemplo)
	if existing, err := b.purchaseService.GetPurchase(ctx, purchaseID); err == nil && existing.Status != domain.PurchaseStatusDraft {
		b.pendingDrafts.Delete(chatID)
		b.clearInlineKeyboard(chatID, messageID)
		b.reply(chatID, "ℹ️ Esta compra já foi confirmada e não pode ser cancelada por aqui.")
		return
	}
	if err := b.purchaseService.DeletePurchase(ctx, purchaseID); err != nil {
		log.Printf("[Telegram Bot] Aviso ao excluir rascunho cancelado %s: %v", purchaseID, err)
	}
	b.pendingDrafts.Delete(chatID)
	editMsg := tgbotapi.NewEditMessageText(chatID, messageID, "❌ Rascunho cancelado e removido do sistema.")
	b.send(editMsg)
}

func (b *BotHandler) sendAllDraftItems(chatID int64, draft *domain.Purchase) {
	var sb strings.Builder
	sb.WriteString("📋 *Lista Completa de Itens:*\n\n")
	for i, it := range draft.Items {
		unit := it.PackageUnit
		if unit == "" {
			unit = "un"
		}
		statusLabel := "🆕 Novo"
		if it.CanonicalProductID != nil {
			if it.CanonicalProductName != "" {
				statusLabel = fmt.Sprintf("🔗 %s", escapeTelegramMarkdown(it.CanonicalProductName))
			} else {
				statusLabel = "🔗 Já cadastrado"
			}
		}
		sb.WriteString(fmt.Sprintf("%d. %s\n   Qtd: %.1f %s | R$ %.2f | %s\n",
			i+1, escapeTelegramMarkdown(it.RawDescription), it.Quantity, escapeTelegramMarkdown(unit), it.TotalPrice, statusLabel))
	}
	b.replyMarkdown(chatID, sb.String())
}

func (b *BotHandler) clearInlineKeyboard(chatID int64, messageID int) {
	editMsg := tgbotapi.NewEditMessageReplyMarkup(chatID, messageID, tgbotapi.InlineKeyboardMarkup{InlineKeyboard: [][]tgbotapi.InlineKeyboardButton{}})
	b.send(editMsg)
}

func (b *BotHandler) handlePantryCallback(ctx context.Context, query *tgbotapi.CallbackQuery) {
	chatID := query.Message.Chat.ID
	data := query.Data
	parts := strings.Split(data, ":")
	if len(parts) < 3 {
		return
	}
	action := parts[1]
	targetID := parts[2]

	switch action {
	case "postpone":
		if b.pantryService != nil {
			id, err := uuid.Parse(targetID)
			if err == nil {
				_ = b.pantryService.UpdateItemStatus(ctx, id, domain.PantryStatusInStock)
			}
		}
		b.replyMarkdown(chatID, "🟢 Perfeito! Registramos que ainda há estoque suficiente.")
		b.clearInlineKeyboard(chatID, query.Message.MessageID)

	case "empty":
		if b.pantryService != nil {
			id, err := uuid.Parse(targetID)
			if err == nil {
				_ = b.pantryService.UpdateItemStatus(ctx, id, domain.PantryStatusOutOfStock)
			}
		}
		b.replyMarkdown(chatID, "🔴 Marcado como *Esgotado*! O item já foi priorizado para reabastecimento.")
		b.clearInlineKeyboard(chatID, query.Message.MessageID)
	}
}

// SendPantryAlert envia alerta proativo de previsão de esgotamento para todos os moradores com Telegram vinculado
func (b *BotHandler) SendPantryAlert(ctx context.Context, alert domain.PantryAlertItem) error {
	if b.getSender() == nil {
		return nil
	}

	users, err := b.userService.ListUsers(ctx, domain.LegacyHouseholdID)
	if err != nil {
		return fmt.Errorf("failed to list users for pantry alert: %w", err)
	}

	avgText := ""
	if alert.AvgCycleDays != nil && *alert.AvgCycleDays > 0 {
		avgText = fmt.Sprintf("\n📊 Consumo médio da casa: 1 reposição a cada %.0f dias.", *alert.AvgCycleDays)
	}

	priceText := ""
	if alert.LowestPricePerUnit > 0 && alert.CheapestStoreName != "" {
		pkgInfo := alert.CheapestPackageInfo
		if pkgInfo == "" {
			pkgInfo = alert.BaseUnit
		}
		priceText = fmt.Sprintf("\n🏪 O *%s* está com o menor preço recente:\n   👉 *R$ %.2f* (%s)",
			escapeTelegramMarkdown(alert.CheapestStoreName), alert.LowestPricePerUnit, escapeTelegramMarkdown(pkgInfo))
	}

	msgText := fmt.Sprintf("☕ *Atenção: O %s da casa deve acabar em %d dias.*%s%s",
		escapeTelegramMarkdown(alert.ProductName),
		alert.DaysRemaining,
		avgText,
		priceText,
	)

	keyboard := tgbotapi.NewInlineKeyboardMarkup(
		tgbotapi.NewInlineKeyboardRow(
			tgbotapi.NewInlineKeyboardButtonData("🟢 Ainda temos", fmt.Sprintf("pantry:postpone:%s", alert.PantryItemID)),
			tgbotapi.NewInlineKeyboardButtonData("🔴 Já acabou", fmt.Sprintf("pantry:empty:%s", alert.PantryItemID)),
		),
	)

	for _, u := range users {
		if u.TelegramChatID != nil && *u.TelegramChatID != 0 {
			msg := tgbotapi.NewMessage(*u.TelegramChatID, msgText)
			msg.ParseMode = "Markdown"
			msg.ReplyMarkup = keyboard
			b.sendMarkdownMessage(msg)
		}
	}

	return nil
}

// downloadFile baixa arquivos do Telegram com retentativas automáticas e reconexão resiliente
func (b *BotHandler) downloadFile(fileID string) ([]byte, error) {
	var lastErr error

	for attempt := 1; attempt <= 3; attempt++ {
		tgFile, err := b.bot.GetFile(tgbotapi.FileConfig{FileID: fileID})
		if err != nil {
			lastErr = fmt.Errorf("bot.GetFile (tentativa %d/3): %w", attempt, err)
			log.Printf("[Telegram Bot] %v. Retentando em 1s...", lastErr)
			time.Sleep(1 * time.Second)
			continue
		}

		if tgFile.FilePath == "" {
			return nil, fmt.Errorf("telegram retornou caminho vazio para o arquivo %s", fileID)
		}

		fileURL := tgFile.Link(b.bot.Token)

		req, err := http.NewRequest(http.MethodGet, fileURL, nil)
		if err != nil {
			return nil, fmt.Errorf("erro ao montar requisição: %w", err)
		}
		req.Header.Set("User-Agent", "ComprasResidenciaisBot/1.0")

		resp, err := b.httpClient.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("httpClient.Do (tentativa %d/3): %w", attempt, err)
			log.Printf("[Telegram Bot] %v. Retentando em 1s...", lastErr)
			time.Sleep(1 * time.Second)
			continue
		}

		if resp.StatusCode != http.StatusOK {
			body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
			_ = resp.Body.Close()
			lastErr = fmt.Errorf("telegram HTTP %d: %s", resp.StatusCode, string(body))
			log.Printf("[Telegram Bot] %v. Retentando em 1s...", lastErr)
			time.Sleep(1 * time.Second)
			continue
		}

		data, err := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if err != nil {
			lastErr = fmt.Errorf("erro ao ler resposta (tentativa %d/3): %w", attempt, err)
			time.Sleep(1 * time.Second)
			continue
		}

		return data, nil
	}

	return nil, fmt.Errorf("todas as 3 tentativas falharam: %w", lastErr)
}

func (b *BotHandler) getSender() telegramSender {
	if b.sender != nil {
		return b.sender
	}
	if b.bot != nil {
		return b.bot
	}
	return nil
}

func (b *BotHandler) send(c tgbotapi.Chattable) error {
	sender := b.getSender()
	if sender == nil {
		return nil
	}
	if _, err := sender.Send(c); err != nil {
		log.Printf("[Telegram Bot] Erro ao enviar mensagem: %v", err)
		return err
	}
	return nil
}

func (b *BotHandler) request(c tgbotapi.Chattable) {
	sender := b.getSender()
	if sender == nil {
		return
	}
	if _, err := sender.Request(c); err != nil {
		log.Printf("[Telegram Bot] Erro ao enviar requisição ao Telegram: %v", err)
	}
}

func (b *BotHandler) sendMarkdownMessage(msg tgbotapi.MessageConfig) {
	if err := b.send(msg); err != nil && msg.ParseMode != "" {
		// Fallback em texto puro caso o parser Markdown do Telegram rejeite alguma formatação
		msg.ParseMode = ""
		_ = b.send(msg)
	}
}

func (b *BotHandler) reply(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	_ = b.send(msg)
}

func (b *BotHandler) replyMarkdown(chatID int64, text string) {
	msg := tgbotapi.NewMessage(chatID, text)
	msg.ParseMode = "Markdown"
	b.sendMarkdownMessage(msg)
}
