package services

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strings"
	"sync"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/pgvector/pgvector-go"
	"golang.org/x/sync/errgroup"
)

// Calibrado empiricamente para gemini-embedding-001 (768d, espaço padrão):
// itens não relacionados ficam <= 0.66; variantes reais do mesmo produto >= 0.80.
const semanticSimilarityThreshold float32 = 0.80

// Desconto negativo aumentaria o total e inflaria o "quanto pagou" no rateio
var errNegativeDiscount = errors.New("o desconto da nota não pode ser negativo")

var (
	accentReplacer = strings.NewReplacer(
		"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A",
		"É", "E", "È", "E", "Ê", "E", "Ë", "E",
		"Í", "I", "Ì", "I", "Î", "I", "Ï", "I",
		"Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
		"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U",
		"Ç", "C",
	)
	packageMeasureRegex  = regexp.MustCompile(`\b\d+(?:[.,]\d+)?\s*(?:KG|G|GR|GRS|MG|L|LT|LTS|ML|UN|UND|UNID|PCT|CX|FD|DP|DZ|SC|PC|GFA|GF|EMB)\b`)
	longNumericCodeRegex = regexp.MustCompile(`\b\d{4,}\b`)
	nonAlphaNumRegex     = regexp.MustCompile(`[^A-Z0-9]+`)
	productPhraseReplacer = strings.NewReplacer(
		" TIPO 1 ", " ",
		" TIPO 2 ", " ",
	)
	productNoiseTokens = map[string]struct{}{
		"UN": {}, "UND": {}, "UNID": {}, "PCT": {}, "CX": {},
		"LT": {}, "KG": {}, "GR": {}, "1UN": {}, "TP1": {}, "TP2": {},
		"T1": {}, "T2": {}, "EMB": {},
	}
)

type purchaseService struct {
	purchaseRepo  ports.PurchaseRepository
	productRepo   ports.CanonicalProductRepository
	storeRepo     ports.StoreRepository
	userRepo      ports.UserRepository
	receiptParser ports.ReceiptParser
	audioParser   ports.AudioParser
	sefazAdapter  ports.SefazAdapterPort
	embedder      ports.EmbeddingProvider
	pantryService ports.PantryService
	cnpjService   ports.CNPJService
	canonicalMu   sync.Mutex
}

func (s *purchaseService) SetPantryService(ps ports.PantryService) {
	s.pantryService = ps
}

func (s *purchaseService) SetCNPJService(cs ports.CNPJService) {
	s.cnpjService = cs
}

// NewPurchaseService instancia o serviço de compras
func NewPurchaseService(
	purchaseRepo ports.PurchaseRepository,
	productRepo ports.CanonicalProductRepository,
	storeRepo ports.StoreRepository,
	userRepo ports.UserRepository,
	receiptParser ports.ReceiptParser,
	sefazAdapter ports.SefazAdapterPort,
	embedder ports.EmbeddingProvider,
) ports.PurchaseService {
	var audioParser ports.AudioParser
	if ap, ok := receiptParser.(ports.AudioParser); ok {
		audioParser = ap
	}

	return &purchaseService{
		purchaseRepo:  purchaseRepo,
		productRepo:   productRepo,
		storeRepo:     storeRepo,
		userRepo:      userRepo,
		receiptParser: receiptParser,
		audioParser:   audioParser,
		sefazAdapter:  sefazAdapter,
		embedder:      embedder,
	}
}

func (s *purchaseService) ProcessReceiptFile(ctx context.Context, fileBytes []byte, mimeType string) (*domain.Purchase, error) {
	if s.receiptParser == nil {
		return nil, errors.New("receipt parser adapter is not configured")
	}

	parsed, err := s.receiptParser.ParseReceipt(ctx, fileBytes, mimeType)
	if err != nil {
		return nil, fmt.Errorf("failed to parse receipt: %w", err)
	}

	return s.buildDraftFromParsed(ctx, parsed, domain.PurchaseOriginLLM)
}

func (s *purchaseService) ProcessFiscalKey(ctx context.Context, key string) (*domain.Purchase, error) {
	if s.sefazAdapter == nil {
		return nil, errors.New("sefaz adapter is not configured")
	}

	parsed, err := s.sefazAdapter.ConsultarChave(ctx, key)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch fiscal key from SEFAZ: %w", err)
	}

	return s.buildDraftFromParsed(ctx, parsed, domain.PurchaseOriginSefaz)
}

func (s *purchaseService) ProcessAudioPurchase(ctx context.Context, audioBytes []byte, mimeType string) (*domain.Purchase, *domain.ParsedAudioIntent, error) {
	if s.audioParser == nil {
		return nil, nil, errors.New("audio parser adapter is not configured")
	}

	intent, err := s.audioParser.ParseAudioIntent(ctx, audioBytes, mimeType)
	if err != nil {
		return nil, nil, fmt.Errorf("failed to parse audio: %w", err)
	}

	if intent.Intent != domain.AudioIntentPurchase || len(intent.Items) == 0 {
		return nil, intent, nil
	}

	storeName := strings.TrimSpace(intent.StoreName)
	if storeName == "" {
		storeName = "Compra por Voz / Feira"
	}

	purchaseDate := intent.PurchasedAt
	if !intent.DateMentioned || purchaseDate.IsZero() {
		purchaseDate = time.Now()
	}

	parsedReceipt := &ports.ParsedReceipt{
		StoreName:   storeName,
		PurchasedAt: purchaseDate,
		TotalAmount: intent.TotalAmount,
		Items:       make([]ports.ParsedReceiptItem, 0, len(intent.Items)),
	}

	for _, item := range intent.Items {
		parsedReceipt.Items = append(parsedReceipt.Items, ports.ParsedReceiptItem{
			RawDescription: item.RawDescription,
			Quantity:       item.Quantity,
			PackageSize:    item.PackageSize,
			PackageUnit:    item.PackageUnit,
			TotalPrice:     item.TotalPrice,
		})
	}

	draft, err := s.buildDraftFromParsed(ctx, parsedReceipt, domain.PurchaseOriginVoice)
	if err != nil {
		return nil, intent, err
	}

	return draft, intent, nil
}

// ensureNewFiscalKey recusa uma nota cuja chave já foi lançada (rascunho ou confirmada).
func (s *purchaseService) ensureNewFiscalKey(ctx context.Context, fiscalKey string) error {
	fiscalKey = strings.TrimSpace(fiscalKey)
	if fiscalKey == "" {
		return nil
	}
	exists, err := s.purchaseRepo.ExistsByFiscalKey(ctx, fiscalKey)
	if err != nil {
		return fmt.Errorf("falha ao verificar nota duplicada: %w", err)
	}
	if exists {
		return domain.ErrDuplicateFiscalKey
	}
	return nil
}

func (s *purchaseService) buildDraftFromParsed(ctx context.Context, parsed *ports.ParsedReceipt, origin domain.PurchaseOrigin) (*domain.Purchase, error) {
	parsed.FiscalKey = strings.TrimSpace(parsed.FiscalKey)
	if err := s.ensureNewFiscalKey(ctx, parsed.FiscalKey); err != nil {
		return nil, err
	}

	storeName := strings.TrimSpace(parsed.StoreName)
	cleanCNPJ := strings.TrimSpace(parsed.StoreCNPJ)

	// Se o nome da loja for omitido ou genérico, mas possuir CNPJ, tenta enriquecer automaticamente via OpenCNPJ
	if (storeName == "" || storeName == "Estabelecimento Não Identificado") && cleanCNPJ != "" && s.cnpjService != nil {
		if details, err := s.cnpjService.Lookup(ctx, cleanCNPJ); err == nil && details != nil {
			storeName = details.DisplayName()
		}
	}

	if storeName == "" {
		storeName = "Estabelecimento Não Identificado"
	}
	store, err := s.storeRepo.FindOrCreateByName(ctx, storeName, parsed.StoreCNPJ)
	if err != nil {
		return nil, fmt.Errorf("error finding/creating store: %w", err)
	}

	purchaseDate := parsed.PurchasedAt
	if purchaseDate.IsZero() {
		purchaseDate = time.Now()
	}

	purchase := &domain.Purchase{
		ID:          uuid.New(),
		StoreID:     store.ID,
		TotalAmount: parsed.TotalAmount,
		PurchasedAt: purchaseDate,
		Status:      domain.PurchaseStatusDraft,
		Origin:      origin,
		FiscalKey:   parsed.FiscalKey,
		IsShared:    true,
		CreatedAt:   time.Now(),
		UpdatedAt:   time.Now(),
		Items:       make([]domain.PurchaseItem, 0, len(parsed.Items)), // Pré-alocação exata
	}

	canonicalHints := make([]string, 0, len(parsed.Items))
	var totalCalculated float64
	for _, itemParsed := range parsed.Items {
		item := domain.PurchaseItem{
			ID:             uuid.New(),
			PurchaseID:     purchase.ID,
			RawDescription: strings.TrimSpace(itemParsed.RawDescription),
			Quantity:       itemParsed.Quantity,
			PackageSize:    itemParsed.PackageSize,
			PackageUnit:    itemParsed.PackageUnit,
			TotalPrice:     itemParsed.TotalPrice,
			CreatedAt:      time.Now(),
		}

		if err := item.NormalizeUnits(); err != nil {
			return nil, fmt.Errorf("error normalizing units for '%s': %w", item.RawDescription, err)
		}

		totalCalculated += item.TotalPrice
		purchase.Items = append(purchase.Items, item)
		canonicalHints = append(canonicalHints, strings.TrimSpace(itemParsed.CanonicalName))
	}

	// No rascunho, faz apenas busca semântica / nome normalizado (somente leitura) para vincular itens já existentes
	// sem poluir canonical_products com novos produtos antes da revisão/confirmação do usuário.
	s.resolveItemsCanonicalProducts(ctx, purchase.Items, canonicalHints, false)

	if purchase.TotalAmount == 0 {
		purchase.TotalAmount = totalCalculated
	}

	if err := s.purchaseRepo.CreatePurchase(ctx, purchase); err != nil {
		return nil, fmt.Errorf("failed to save draft purchase: %w", err)
	}

	return purchase, nil
}

// UpdateDraftMetadata associa morador e origem (ex: TELEGRAM) a um rascunho ainda não confirmado.
func (s *purchaseService) UpdateDraftMetadata(ctx context.Context, purchaseID, userID uuid.UUID, origin domain.PurchaseOrigin) (*domain.Purchase, error) {
	if purchaseID == uuid.Nil {
		return nil, errors.New("id da compra é obrigatório")
	}
	if userID != uuid.Nil {
		if _, err := s.userRepo.FindByID(ctx, userID); err != nil {
			return nil, fmt.Errorf("invalid user_id: %w", err)
		}
	}
	if err := s.purchaseRepo.UpdateDraftMetadata(ctx, purchaseID, userID, origin); err != nil {
		return nil, err
	}
	return s.purchaseRepo.GetPurchaseByID(ctx, purchaseID)
}

func (s *purchaseService) ConfirmPurchase(ctx context.Context, purchase *domain.Purchase) (*domain.Purchase, error) {
	if purchase.ID == uuid.Nil {
		return nil, errors.New("id da compra é obrigatório")
	}

	if purchase.UserID == uuid.Nil {
		return nil, errors.New("user_id (comprador) is mandatory to confirm purchase")
	}

	_, err := s.userRepo.FindByID(ctx, purchase.UserID)
	if err != nil {
		return nil, fmt.Errorf("invalid user_id: %w", err)
	}

	existing, err := s.purchaseRepo.GetPurchaseByID(ctx, purchase.ID)
	if err != nil {
		return nil, fmt.Errorf("compra não encontrada: %w", err)
	}
	// Compra já confirmada só muda pela edição (restrita ao admin), nunca por nova confirmação
	if existing.Status != domain.PurchaseStatusDraft {
		return nil, errors.New("apenas compras em rascunho podem ser confirmadas")
	}

	if purchase.StoreID == uuid.Nil {
		purchase.StoreID = existing.StoreID
	} else {
		if _, err := s.storeRepo.GetByID(ctx, purchase.StoreID); err != nil {
			return nil, fmt.Errorf("estabelecimento inválido: %w", err)
		}
	}

	if purchase.PurchasedAt.IsZero() {
		purchase.PurchasedAt = existing.PurchasedAt
	}
	purchase.PurchasedAt = domain.NormalizeLegacyMidnightUTC(purchase.PurchasedAt)

	if purchase.Origin == "" {
		purchase.Origin = existing.Origin
	}

	if purchase.FiscalKey == "" {
		purchase.FiscalKey = existing.FiscalKey
	}

	if purchase.CreatedAt.IsZero() {
		purchase.CreatedAt = existing.CreatedAt
	}

	if purchase.Discount < 0 {
		return nil, errNegativeDiscount
	}
	if len(purchase.Items) == 0 {
		return nil, errors.New("a compra precisa conter pelo menos um item")
	}

	var total float64
	for i := range purchase.Items {
		item := &purchase.Items[i]
		if item.ID == uuid.Nil {
			item.ID = uuid.New()
		}
		item.PurchaseID = purchase.ID
		if item.CreatedAt.IsZero() {
			item.CreatedAt = time.Now()
		}
		item.UpdatedAt = time.Now()

		if err := item.NormalizeUnits(); err != nil {
			return nil, err
		}
		effectiveItemPrice := item.TotalPrice - item.Discount
		if effectiveItemPrice < 0 {
			effectiveItemPrice = 0
		}
		total += effectiveItemPrice
	}

	// Resolução concorrente e deduplicada de itens sem produto canônico (criando novos apenas se necessário)
	s.resolveItemsCanonicalProducts(ctx, purchase.Items, nil, true)

	purchase.TotalAmount = total - purchase.Discount
	if purchase.TotalAmount < 0 {
		purchase.TotalAmount = 0
	}
	purchase.Status = domain.PurchaseStatusConfirmed
	purchase.UpdatedAt = time.Now()

	if err := s.purchaseRepo.UpdatePurchase(ctx, purchase); err != nil {
		return nil, fmt.Errorf("failed to update and confirm purchase: %w", err)
	}

	s.triggerPantryRecalculation(ctx, purchase.Items)

	return purchase, nil
}

// UpdatePurchase atualiza uma compra existente (valores de itens, quantidades, loja, morador, data)
// e recalcula automaticamente o valor total da nota e preços unitários normalizados.
func (s *purchaseService) UpdatePurchase(ctx context.Context, purchase *domain.Purchase) (*domain.Purchase, error) {
	if purchase.ID == uuid.Nil {
		return nil, errors.New("id da compra é obrigatório")
	}

	existing, err := s.purchaseRepo.GetPurchaseByID(ctx, purchase.ID)
	if err != nil {
		return nil, fmt.Errorf("compra não encontrada: %w", err)
	}

	if purchase.UserID == uuid.Nil {
		purchase.UserID = existing.UserID
	} else {
		if _, err := s.userRepo.FindByID(ctx, purchase.UserID); err != nil {
			return nil, fmt.Errorf("morador inválido: %w", err)
		}
	}

	if purchase.StoreID == uuid.Nil {
		purchase.StoreID = existing.StoreID
	} else {
		if _, err := s.storeRepo.GetByID(ctx, purchase.StoreID); err != nil {
			return nil, fmt.Errorf("estabelecimento inválido: %w", err)
		}
	}

	if purchase.PurchasedAt.IsZero() {
		purchase.PurchasedAt = existing.PurchasedAt
	}
	purchase.PurchasedAt = domain.NormalizeLegacyMidnightUTC(purchase.PurchasedAt)

	if purchase.Status == "" {
		// Se a compra era rascunho e agora possui um comprador associado, promove automaticamente para confirmada
		if existing.Status == domain.PurchaseStatusDraft && purchase.UserID != uuid.Nil {
			purchase.Status = domain.PurchaseStatusConfirmed
		} else {
			purchase.Status = existing.Status
		}
	}

	if purchase.Origin == "" {
		purchase.Origin = existing.Origin
	}

	if purchase.FiscalKey == "" {
		purchase.FiscalKey = existing.FiscalKey
	}

	if purchase.CreatedAt.IsZero() {
		purchase.CreatedAt = existing.CreatedAt
	}

	if purchase.Discount < 0 {
		return nil, errNegativeDiscount
	}
	if len(purchase.Items) == 0 {
		return nil, errors.New("a compra precisa conter pelo menos um item")
	}

	var total float64
	for i := range purchase.Items {
		item := &purchase.Items[i]
		if item.ID == uuid.Nil {
			item.ID = uuid.New()
		}
		item.PurchaseID = purchase.ID
		if item.CreatedAt.IsZero() {
			item.CreatedAt = time.Now()
		}
		item.UpdatedAt = time.Now()

		if err := item.NormalizeUnits(); err != nil {
			return nil, fmt.Errorf("erro ao normalizar item '%s': %w", item.RawDescription, err)
		}
		effectiveItemPrice := item.TotalPrice - item.Discount
		if effectiveItemPrice < 0 {
			effectiveItemPrice = 0
		}
		total += effectiveItemPrice
	}

	// Resolução concorrente e deduplicada para itens novos ou modificados
	s.resolveItemsCanonicalProducts(ctx, purchase.Items, nil, true)

	// Recalcula o valor total da nota a partir dos itens corrigidos
	purchase.TotalAmount = total - purchase.Discount
	if purchase.TotalAmount < 0 {
		purchase.TotalAmount = 0
	}
	purchase.UpdatedAt = time.Now()

	if err := s.purchaseRepo.UpdatePurchase(ctx, purchase); err != nil {
		return nil, fmt.Errorf("falha ao persistir atualização da compra: %w", err)
	}

	s.triggerPantryRecalculation(ctx, existing.Items, purchase.Items)

	return purchase, nil
}

func (s *purchaseService) CreateManualPurchase(ctx context.Context, purchase *domain.Purchase) (*domain.Purchase, error) {
	if purchase.UserID == uuid.Nil {
		return nil, errors.New("user_id is required")
	}
	if purchase.StoreID == uuid.Nil {
		return nil, errors.New("store_id is required")
	}
	if purchase.Discount < 0 {
		return nil, errNegativeDiscount
	}
	purchase.FiscalKey = strings.TrimSpace(purchase.FiscalKey)
	if err := s.ensureNewFiscalKey(ctx, purchase.FiscalKey); err != nil {
		return nil, err
	}

	if purchase.ID == uuid.Nil {
		purchase.ID = uuid.New()
	}
	if purchase.PurchasedAt.IsZero() {
		purchase.PurchasedAt = time.Now().In(domain.AppLocation())
	} else {
		purchase.PurchasedAt = domain.NormalizeLegacyMidnightUTC(purchase.PurchasedAt)
	}
	purchase.Origin = domain.PurchaseOriginManual
	purchase.Status = domain.PurchaseStatusConfirmed
	purchase.CreatedAt = time.Now()
	purchase.UpdatedAt = time.Now()

	var total float64
	for i := range purchase.Items {
		purchase.Items[i].ID = uuid.New()
		purchase.Items[i].PurchaseID = purchase.ID
		purchase.Items[i].CreatedAt = time.Now()

		if err := purchase.Items[i].NormalizeUnits(); err != nil {
			return nil, err
		}
		effectiveItemPrice := purchase.Items[i].TotalPrice - purchase.Items[i].Discount
		if effectiveItemPrice < 0 {
			effectiveItemPrice = 0
		}
		total += effectiveItemPrice
	}

	// Resolução concorrente e deduplicada de itens sem produto canônico (criando novos apenas se necessário)
	s.resolveItemsCanonicalProducts(ctx, purchase.Items, nil, true)

	purchase.TotalAmount = total - purchase.Discount
	if purchase.TotalAmount < 0 {
		purchase.TotalAmount = 0
	}
	if err := s.purchaseRepo.CreatePurchase(ctx, purchase); err != nil {
		return nil, fmt.Errorf("failed to save manual purchase: %w", err)
	}

	s.triggerPantryRecalculation(ctx, purchase.Items)

	return purchase, nil
}

func (s *purchaseService) GetPurchase(ctx context.Context, id uuid.UUID) (*domain.Purchase, error) {
	return s.purchaseRepo.GetPurchaseByID(ctx, id)
}

func (s *purchaseService) ListPurchases(ctx context.Context, limit, offset int, status domain.PurchaseStatus) ([]domain.Purchase, error) {
	// Teto evita que ?limit=2000000000 reserve memória gigante e derrube o processo
	if limit <= 0 {
		limit = 20
	}
	limit = min(limit, 200)
	offset = max(offset, 0)
	return s.purchaseRepo.ListPurchases(ctx, limit, offset, status)
}

func (s *purchaseService) DeletePurchase(ctx context.Context, id uuid.UUID) error {
	if id == uuid.Nil {
		return errors.New("id da compra é obrigatório")
	}
	var existingItems []domain.PurchaseItem
	if s.pantryService != nil {
		if existing, err := s.purchaseRepo.GetPurchaseByID(ctx, id); err == nil && existing != nil {
			existingItems = existing.Items
		}
	}
	if err := s.purchaseRepo.DeletePurchase(ctx, id); err != nil {
		return err
	}
	s.triggerPantryRecalculation(ctx, existingItems)
	return nil
}

func (s *purchaseService) DeletePurchaseItem(ctx context.Context, purchaseID, itemID uuid.UUID) (*domain.Purchase, error) {
	if purchaseID == uuid.Nil {
		return nil, errors.New("id da compra é obrigatório")
	}
	if itemID == uuid.Nil {
		return nil, errors.New("id do item é obrigatório")
	}
	var removedItems []domain.PurchaseItem
	if s.pantryService != nil {
		if existing, err := s.purchaseRepo.GetPurchaseByID(ctx, purchaseID); err == nil && existing != nil {
			for _, it := range existing.Items {
				if it.ID == itemID {
					removedItems = append(removedItems, it)
					break
				}
			}
		}
	}
	updated, err := s.purchaseRepo.DeletePurchaseItem(ctx, purchaseID, itemID)
	if err != nil {
		return nil, err
	}
	s.triggerPantryRecalculation(ctx, removedItems)
	return updated, nil
}

// resolveItemsCanonicalProducts realiza deduplicação em memória das descrições normalizadas e
// executa chamadas de embedding de forma concorrente usando worker pool com limite 5.
// Quando createIfMissing é false (rascunho), realiza apenas vinculação somente leitura com produtos existentes.
// Quando createIfMissing é true (confirmação/manual), serializa o check-then-create para evitar duplicatas concorrentes.
func (s *purchaseService) resolveItemsCanonicalProducts(ctx context.Context, items []domain.PurchaseItem, canonicalHints []string, createIfMissing bool) {
	if s.productRepo == nil || len(items) == 0 {
		return
	}

	type descKey struct {
		normalizedPrimary string
		normalizedRaw     string
		baseUnit          string
		skipAutoMatch     bool
	}

	type pendingItem struct {
		primaryText   string
		rawText       string
		baseUnit      string
		skipAutoMatch bool
	}

	uniquePending := make(map[descKey]pendingItem)
	itemKeys := make([]descKey, len(items))
	for i := range items {
		if items[i].CanonicalProductID != nil || strings.TrimSpace(items[i].RawDescription) == "" {
			continue
		}

		primaryText := items[i].RawDescription
		if i < len(canonicalHints) && strings.TrimSpace(canonicalHints[i]) != "" {
			primaryText = canonicalHints[i]
		}

		k := descKey{
			normalizedPrimary: normalizeProductNameForMatch(primaryText),
			normalizedRaw:     normalizeProductNameForMatch(items[i].RawDescription),
			baseUnit:          items[i].PackageUnit,
			skipAutoMatch:     items[i].SkipAutoMatch,
		}
		itemKeys[i] = k
		if _, exists := uniquePending[k]; !exists {
			uniquePending[k] = pendingItem{
				primaryText:   primaryText,
				rawText:       items[i].RawDescription,
				baseUnit:      items[i].PackageUnit,
				skipAutoMatch: items[i].SkipAutoMatch,
			}
		}
	}

	if len(uniquePending) == 0 {
		return
	}

	type resolvedProduct struct {
		id   uuid.UUID
		name string
	}

	resolved := make(map[descKey]resolvedProduct, len(uniquePending))
	var mu sync.Mutex

	g, gCtx := errgroup.WithContext(ctx)
	g.SetLimit(5) // Limita a 5 workers para respeitar limites de taxa e não saturar conexões

	for key, pending := range uniquePending {
		g.Go(func() error {
			canProd, err := s.resolveCanonicalProduct(gCtx, pending.primaryText, pending.rawText, pending.baseUnit, createIfMissing, pending.skipAutoMatch)
			if err == nil && canProd != nil {
				mu.Lock()
				resolved[key] = resolvedProduct{id: canProd.ID, name: canProd.Name}
				mu.Unlock()
			}
			return nil
		})
	}
	_ = g.Wait()

	for i := range items {
		if items[i].CanonicalProductID == nil {
			if match, found := resolved[itemKeys[i]]; found {
				idCopy := match.id
				items[i].CanonicalProductID = &idCopy
				items[i].CanonicalProductName = match.name
			}
		}
	}
}

// resolveCanonicalProduct localiza um produto canônico existente por nome normalizado ou similaridade semântica
// (pgvector com threshold calibrado e mesma base_unit). Só cria um novo produto quando createIfMissing == true.
// Quando skipAutoMatch == true (desvinculado manualmente pelo usuário), pula o merge semântico para criar um produto próprio.
func (s *purchaseService) resolveCanonicalProduct(ctx context.Context, primaryText, rawDesc, baseUnit string, createIfMissing, skipAutoMatch bool) (*domain.CanonicalProduct, error) {
	if s.productRepo == nil {
		return nil, nil
	}

	cleanedPrimary := cleanProductDescription(primaryText)
	cleanedRaw := cleanProductDescription(rawDesc)
	if cleanedPrimary == "" {
		cleanedPrimary = cleanedRaw
	}
	if cleanedPrimary == "" {
		return nil, nil
	}

	normalizedPrimary := strings.ToLower(cleanedPrimary)
	normalizedRaw := strings.ToLower(cleanedRaw)

	// 1. Fast-path / fallback por nome normalizado (acento-insensível, sem pesos/códigos e mesma base_unit)
	if matched, err := s.findByNormalizedNames(ctx, normalizedPrimary, normalizedRaw, baseUnit); err != nil {
		return nil, err
	} else if matched != nil {
		return matched, nil
	}

	// 2. Geração de embedding fora do lock para manter concorrência no I/O de rede
	var vec pgvector.Vector
	var hasVec bool
	if s.embedder != nil {
		generatedVec, err := s.embedder.GenerateEmbedding(ctx, cleanedPrimary)
		if err != nil {
			slog.WarnContext(ctx, "Failed to generate embedding", slog.String("description", cleanedPrimary), slog.Any("error", err))
		} else if len(generatedVec.Slice()) > 0 {
			vec = generatedVec
			hasVec = true
		}
	}

	// 3. Se estamos em modo somente leitura (DRAFT), apenas consulta pgvector sem criar produtos
	if !createIfMissing {
		if !hasVec || skipAutoMatch {
			return nil, nil
		}
		return s.findBySemanticEmbedding(ctx, cleanedPrimary, baseUnit, vec)
	}

	// 4. Em modo confirmação/criação, serializa check-then-create para eliminar race conditions entre workers
	s.canonicalMu.Lock()
	defer s.canonicalMu.Unlock()

	// Revalida por nome normalizado (outro worker da mesma nota pode ter acabado de criar)
	if matched, err := s.findByNormalizedNames(ctx, normalizedPrimary, normalizedRaw, baseUnit); err != nil {
		return nil, err
	} else if matched != nil {
		return matched, nil
	}

	// Revalida semanticamente via pgvector (respeitando compatibilidade de base_unit), exceto se usuário desvinculou
	if !hasVec {
		// Sem embedding válido não inserimos vetor vazio em coluna vector(768)
		return nil, nil
	}
	if !skipAutoMatch {
		matched, err := s.findBySemanticEmbedding(ctx, cleanedPrimary, baseUnit, vec)
		if err != nil {
			return nil, err
		}
		if matched != nil {
			return matched, nil
		}
	}

	// Não encontrado nem por nome normalizado nem semanticamente: cria novo produto canônico
	newProd := &domain.CanonicalProduct{
		ID:        uuid.New(),
		Name:      cleanedPrimary,
		Category:  "Geral",
		BaseUnit:  baseUnit,
		Embedding: vec,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
	}

	if err := s.productRepo.Create(ctx, newProd); err != nil {
		slog.ErrorContext(ctx, "Error creating canonical product", slog.String("name", cleanedPrimary), slog.Any("error", err))
		return nil, err
	}

	slog.InfoContext(ctx, "Created new canonical product",
		slog.String("product_id", newProd.ID.String()),
		slog.String("name", newProd.Name),
		slog.String("base_unit", newProd.BaseUnit),
	)

	return newProd, nil
}

func (s *purchaseService) findByNormalizedNames(ctx context.Context, normalizedPrimary, normalizedRaw, baseUnit string) (*domain.CanonicalProduct, error) {
	candidates := []string{normalizedPrimary}
	if normalizedRaw != "" && normalizedRaw != normalizedPrimary {
		candidates = append(candidates, normalizedRaw)
	}

	for _, candidate := range candidates {
		if candidate == "" {
			continue
		}
		existing, err := s.productRepo.FindByNormalizedName(ctx, candidate, baseUnit)
		if err == nil && existing != nil {
			slog.DebugContext(ctx, "Canonical product matched by normalized name",
				slog.String("query", candidate),
				slog.String("base_unit", baseUnit),
				slog.String("product_id", existing.ID.String()),
				slog.String("product_name", existing.Name),
			)
			return existing, nil
		}
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			slog.ErrorContext(ctx, "Error searching canonical product by normalized name",
				slog.String("query", candidate),
				slog.Any("error", err),
			)
			return nil, err
		}
	}

	return nil, nil
}

func (s *purchaseService) findBySemanticEmbedding(ctx context.Context, description, baseUnit string, vec pgvector.Vector) (*domain.CanonicalProduct, error) {
	nearest, similarity, err := s.productRepo.FindNearestByEmbedding(ctx, vec, baseUnit, semanticSimilarityThreshold)
	if err == nil && nearest != nil && similarity >= semanticSimilarityThreshold {
		slog.DebugContext(ctx, "Canonical product matched semantically via pgvector",
			slog.String("description", description),
			slog.String("base_unit", baseUnit),
			slog.String("product_id", nearest.ID.String()),
			slog.String("product_name", nearest.Name),
			slog.Float64("similarity", float64(similarity)),
			slog.Float64("threshold", float64(semanticSimilarityThreshold)),
		)
		return nearest, nil
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		slog.ErrorContext(ctx, "Error in pgvector semantic search (aborting auto-create to prevent duplicates)",
			slog.String("description", description),
			slog.Any("error", err),
		)
		return nil, err
	}

	slog.DebugContext(ctx, "No semantic match above threshold",
		slog.String("description", description),
		slog.String("base_unit", baseUnit),
		slog.Float64("best_similarity", float64(similarity)),
		slog.Float64("threshold", float64(semanticSimilarityThreshold)),
	)
	return nil, nil
}

// cleanProductDescription normaliza descrições de cupons fiscais removendo acentos,
// pesos/volumes colados (ex: 5KG, 500ML, 1L), códigos numéricos longos, pontuação e stopwords.
func cleanProductDescription(raw string) string {
	upper := strings.ToUpper(strings.TrimSpace(raw))
	if upper == "" {
		return ""
	}

	cleaned := accentReplacer.Replace(upper)
	cleaned = packageMeasureRegex.ReplaceAllString(cleaned, " ")
	cleaned = longNumericCodeRegex.ReplaceAllString(cleaned, " ")
	cleaned = nonAlphaNumRegex.ReplaceAllString(cleaned, " ")
	cleaned = productPhraseReplacer.Replace(" " + cleaned + " ")

	fields := strings.Fields(cleaned)
	filtered := make([]string, 0, len(fields))
	for _, token := range fields {
		if _, isNoise := productNoiseTokens[token]; isNoise {
			continue
		}
		filtered = append(filtered, token)
	}

	if len(filtered) == 0 {
		fallback := nonAlphaNumRegex.ReplaceAllString(accentReplacer.Replace(upper), " ")
		return strings.Join(strings.Fields(fallback), " ")
	}
	return strings.Join(filtered, " ")
}

func normalizeProductNameForMatch(raw string) string {
	return strings.ToLower(cleanProductDescription(raw))
}

func (s *purchaseService) triggerPantryRecalculation(ctx context.Context, itemGroups ...[]domain.PurchaseItem) {
	if s.pantryService == nil {
		return
	}
	seen := make(map[uuid.UUID]struct{})
	for _, items := range itemGroups {
		for _, item := range items {
			if item.CanonicalProductID != nil && *item.CanonicalProductID != uuid.Nil {
				if _, ok := seen[*item.CanonicalProductID]; !ok {
					seen[*item.CanonicalProductID] = struct{}{}
					if err := s.pantryService.RecalculateProductConsumption(ctx, *item.CanonicalProductID); err != nil {
						slog.Warn("Failed to recalculate pantry consumption after purchase", "product_id", *item.CanonicalProductID, "error", err)
					}
				}
			}
		}
	}
}
