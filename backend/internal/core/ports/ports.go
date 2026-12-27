package ports

import (
	"context"
	"time"

	"ComprasResidenciais/internal/core/domain"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

// DeleteUserResult descreve a ação tomada ao solicitar a remoção de um usuário
type DeleteUserAction string

const (
	UserActionDeleted DeleteUserAction = "DELETED"
	UserActionBlocked DeleteUserAction = "BLOCKED"
)

type DeleteUserResult struct {
	Action  DeleteUserAction `json:"action"`
	Message string           `json:"message"`
	UserID  uuid.UUID        `json:"user_id"`
}

// UserRepository define o contrato para armazenamento de moradores/usuários
type UserRepository interface {
	Create(ctx context.Context, user *domain.User) error
	GetByID(ctx context.Context, householdID, id uuid.UUID) (*domain.User, error)
	// FindByID ignora a casa: só para identificar quem está logado e para as compras, até elas terem casa.
	FindByID(ctx context.Context, id uuid.UUID) (*domain.User, error)
	GetByEmail(ctx context.Context, email string) (*domain.User, error)
	FindByTelegramChatID(ctx context.Context, chatID int64) (*domain.User, error)
	LinkTelegramChatID(ctx context.Context, userID uuid.UUID, chatID int64, username string) error
	CreateTelegramLinkToken(ctx context.Context, userID uuid.UUID) (string, error)
	ValidateTelegramLinkToken(ctx context.Context, token string) (*domain.User, error)
	UnlinkTelegramChatID(ctx context.Context, householdID, userID uuid.UUID) error
	ListAll(ctx context.Context, householdID uuid.UUID) ([]domain.User, error)
	Update(ctx context.Context, user *domain.User) error
	Delete(ctx context.Context, householdID, id uuid.UUID) error
	Block(ctx context.Context, householdID, id uuid.UUID) error
	Count(ctx context.Context) (int64, error)
	CountAdmins(ctx context.Context, householdID uuid.UUID) (int64, error)
	CountPurchasesByUserID(ctx context.Context, id uuid.UUID) (int64, error)
}

// StoreRepository define o contrato para estabelecimentos comerciais
type StoreRepository interface {
	FindOrCreateByName(ctx context.Context, name string, cnpj string) (*domain.Store, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.Store, error)
	ListAll(ctx context.Context) ([]domain.Store, error)
	Update(ctx context.Context, store *domain.Store) error
	Delete(ctx context.Context, id uuid.UUID) error
}

// CanonicalProductRepository define o contrato para produtos com suporte a busca vetorial (pgvector)
type CanonicalProductRepository interface {
	Create(ctx context.Context, product *domain.CanonicalProduct) error
	GetByID(ctx context.Context, id uuid.UUID) (*domain.CanonicalProduct, error)
	FindNearestByEmbedding(ctx context.Context, embedding pgvector.Vector, baseUnit string, minSimilarity float32) (*domain.CanonicalProduct, float32, error)
	FindByNormalizedName(ctx context.Context, normalizedName, baseUnit string) (*domain.CanonicalProduct, error)
	SearchSemantic(ctx context.Context, vec pgvector.Vector, minSimilarity float32, limit int) ([]domain.CanonicalProduct, error)
	SearchByName(ctx context.Context, query string) ([]domain.CanonicalProduct, error)
	ListAll(ctx context.Context) ([]domain.CanonicalProduct, error)
}

// PurchaseRepository define o contrato de persistência de compras e itens
type PurchaseRepository interface {
	CreatePurchase(ctx context.Context, purchase *domain.Purchase) error
	UpdatePurchase(ctx context.Context, purchase *domain.Purchase) error
	UpdateDraftMetadata(ctx context.Context, id, userID uuid.UUID, origin domain.PurchaseOrigin) error
	GetPurchaseByID(ctx context.Context, id uuid.UUID) (*domain.Purchase, error)
	ListPurchases(ctx context.Context, limit int, offset int, status domain.PurchaseStatus) ([]domain.Purchase, error)
	DeletePurchase(ctx context.Context, id uuid.UUID) error
	DeletePurchaseItem(ctx context.Context, purchaseID, itemID uuid.UUID) (*domain.Purchase, error)
	// ExistsByFiscalKey diz se já há compra (rascunho ou confirmada) com esta chave de acesso da nota
	ExistsByFiscalKey(ctx context.Context, fiscalKey string) (bool, error)

	// Consultas analíticas
	GetPriceComparison(ctx context.Context, canonicalProductID uuid.UUID) (*domain.PriceComparisonView, error)
	GetMonthlyOscillation(ctx context.Context, canonicalProductID uuid.UUID) (*domain.MonthlyPriceOscillation, error)
	GetGlobalSummary(ctx context.Context, month time.Time) (*domain.GlobalSummaryView, error)
	GetCatalogWithPrices(ctx context.Context, q domain.CatalogQuery) ([]domain.CatalogItemView, error)
	GetCatalogCategories(ctx context.Context) ([]string, error)
}

// ProductPurchasePoint representa um registro histórico de compra para cálculo de consumo
type ProductPurchasePoint struct {
	PurchasedAt time.Time
	TotalUnits  float64
	Quantity    float64
	PackageSize float64
	PackageUnit string
}

// PantryRepository define o contrato de persistência para a Despensa Inteligente
type PantryRepository interface {
	UpsertPantryItem(ctx context.Context, item *domain.PantryItem) error
	GetByCanonicalProductID(ctx context.Context, canonicalProductID uuid.UUID) (*domain.PantryItem, error)
	GetByID(ctx context.Context, id uuid.UUID) (*domain.PantryItem, error)
	ListAllViews(ctx context.Context) ([]domain.PantryItemView, error)
	UpdateStatus(ctx context.Context, id uuid.UUID, status domain.PantryItemStatus) error
	ToggleMonitored(ctx context.Context, id uuid.UUID, isMonitored bool) error
	ListItemsPendingAlert(ctx context.Context, horizonDays int) ([]domain.PantryAlertItem, error)
	MarkAlertSent(ctx context.Context, id uuid.UUID, alertedAt time.Time) error
	GetProductPurchaseHistory(ctx context.Context, canonicalProductID uuid.UUID) ([]ProductPurchasePoint, error)
	GetAllProductsPurchaseHistory(ctx context.Context) (map[uuid.UUID][]ProductPurchasePoint, error)
	ListAllPantryItems(ctx context.Context) (map[uuid.UUID]*domain.PantryItem, error)
}

// ParsedReceiptItem representa os dados de item brutos extraídos pela LLM ou SEFAZ
type ParsedReceiptItem struct {
	RawDescription string  `json:"raw_description"`
	CanonicalName  string  `json:"canonical_name,omitempty"`
	Quantity       float64 `json:"quantity"`
	PackageSize    float64 `json:"package_size"`
	PackageUnit    string  `json:"package_unit"`
	TotalPrice     float64 `json:"total_price"`
}

// ParsedReceipt representa o resultado da interpretação de uma nota fiscal
type ParsedReceipt struct {
	StoreName   string              `json:"store_name"`
	StoreCNPJ   string              `json:"store_cnpj"`
	PurchasedAt time.Time           `json:"purchased_at"`
	TotalAmount float64             `json:"total_amount"`
	FiscalKey   string              `json:"fiscal_key"`
	Items       []ParsedReceiptItem `json:"items"`
}

// ReceiptParser define a porta para interpretadores de notas fiscais (Gemini Multimodal, SEFAZ, etc)
type ReceiptParser interface {
	ParseReceipt(ctx context.Context, fileBytes []byte, mimeType string) (*ParsedReceipt, error)
}

// AudioParser define a porta para transcrição e interpretação de áudios/mensagens de voz
type AudioParser interface {
	ParseAudioIntent(ctx context.Context, audioBytes []byte, mimeType string) (*domain.ParsedAudioIntent, error)
}

// SefazAdapterPort define a porta para consultas de NFe/NFCe via SEFAZ
type SefazAdapterPort interface {
	ConsultarChave(ctx context.Context, chaveNFe string) (*ParsedReceipt, error)
}

// EmbeddingProvider define a porta para geração de vetores de embedding
type EmbeddingProvider interface {
	GenerateEmbedding(ctx context.Context, text string) (pgvector.Vector, error)
}

// --- Casos de Uso (Primary / Inbound Ports) ---

// PurchaseService define os casos de uso para compras
type PurchaseService interface {
	ProcessReceiptFile(ctx context.Context, fileBytes []byte, mimeType string) (*domain.Purchase, error)
	ProcessFiscalKey(ctx context.Context, key string) (*domain.Purchase, error)
	ProcessAudioPurchase(ctx context.Context, audioBytes []byte, mimeType string) (*domain.Purchase, *domain.ParsedAudioIntent, error)
	UpdateDraftMetadata(ctx context.Context, purchaseID, userID uuid.UUID, origin domain.PurchaseOrigin) (*domain.Purchase, error)
	ConfirmPurchase(ctx context.Context, purchase *domain.Purchase) (*domain.Purchase, error)
	UpdatePurchase(ctx context.Context, purchase *domain.Purchase) (*domain.Purchase, error)
	CreateManualPurchase(ctx context.Context, purchase *domain.Purchase) (*domain.Purchase, error)
	GetPurchase(ctx context.Context, id uuid.UUID) (*domain.Purchase, error)
	ListPurchases(ctx context.Context, limit, offset int, status domain.PurchaseStatus) ([]domain.Purchase, error)
	DeletePurchase(ctx context.Context, id uuid.UUID) error
	DeletePurchaseItem(ctx context.Context, purchaseID, itemID uuid.UUID) (*domain.Purchase, error)
	SetPantryService(pantryService PantryService)
	SetCNPJService(cnpjService CNPJService)
}

// AnalyticsService define os casos de uso analíticos e inteligência de preços
type AnalyticsService interface {
	GetPriceComparison(ctx context.Context, canonicalProductID uuid.UUID) (*domain.PriceComparisonView, error)
	GetMonthlyOscillation(ctx context.Context, canonicalProductID uuid.UUID) (*domain.MonthlyPriceOscillation, error)
	GetGlobalSummary(ctx context.Context, month time.Time) (*domain.GlobalSummaryView, error)
	SearchProducts(ctx context.Context, query string) ([]domain.CanonicalProduct, error)
	GetCatalogWithPrices(ctx context.Context, q domain.CatalogQuery) ([]domain.CatalogItemView, error)
	GetCatalogCategories(ctx context.Context) ([]string, error)
}

// UserService define os casos de uso para gerenciamento de moradores
type UserService interface {
	CreateUser(ctx context.Context, householdID uuid.UUID, name, email, phone, password, role string) (*domain.User, error)
	ListUsers(ctx context.Context, householdID uuid.UUID) ([]domain.User, error)
	UpdateUser(ctx context.Context, householdID, id uuid.UUID, name, email, phone, role string, isBlocked bool, newPassword string) (*domain.User, error)
	DeleteUser(ctx context.Context, householdID, id uuid.UUID) (*DeleteUserResult, error)
	FindByTelegramChatID(ctx context.Context, chatID int64) (*domain.User, error)
	LinkTelegramByToken(ctx context.Context, token string, chatID int64, username string) (*domain.User, error)
	CreateTelegramLinkToken(ctx context.Context, householdID, userID uuid.UUID) (string, error)
	UnlinkTelegram(ctx context.Context, householdID, userID uuid.UUID) error
}

// AuthService define os contratos para autenticação, setup inicial e validação de tokens
type AuthService interface {
	Login(ctx context.Context, email, password string) (*domain.LoginResponse, error)
	SetupInitialAdmin(ctx context.Context, name, email, password string) (*domain.LoginResponse, error)
	GetAuthStatus(ctx context.Context) (bool, error)
	ValidateToken(ctx context.Context, tokenString string) (*domain.User, error)
	// InvalidateUser descarta o usuário do cache de autenticação após alteração ou bloqueio
	InvalidateUser(id uuid.UUID)
}

// PantryService define os casos de uso para a Despensa Inteligente e o algoritmo de previsão
type PantryService interface {
	ListPantryItems(ctx context.Context) ([]domain.PantryItemView, error)
	UpdateItemStatus(ctx context.Context, id uuid.UUID, status domain.PantryItemStatus) error
	ToggleItemMonitored(ctx context.Context, id uuid.UUID, isMonitored bool) error
	RecalculateProductConsumption(ctx context.Context, canonicalProductID uuid.UUID) error
	RecalculateAllPantryItems(ctx context.Context) error
	CheckAndDispatchPantryAlerts(ctx context.Context) ([]domain.PantryAlertItem, error)
}

// CNPJService define a porta para consulta e enriquecimento de dados cadastrais de estabelecimentos comerciais
type CNPJService interface {
	Lookup(ctx context.Context, cnpj string) (*domain.CNPJDetails, error)
}

// CEPService define a porta para consulta e resolução de endereços a partir de Código de Endereçamento Postal (CEP)
type CEPService interface {
	Lookup(ctx context.Context, cep string) (*domain.CEPDetails, error)
}

// SettlementRepository define o contrato de persistência para o módulo de conciliação financeira e Pix
type SettlementRepository interface {
	GetCumulativeData(ctx context.Context) ([]domain.User, map[uuid.UUID]float64, []domain.SettlementTransfer, error)
	CreateTransfer(ctx context.Context, transfer *domain.SettlementTransfer) error
	ListRecentTransfers(ctx context.Context, limit int) ([]domain.SettlementTransfer, error)
	UpdateUserSplitConfig(ctx context.Context, userID uuid.UUID, pixKey, pixKeyType, pixCity string, splitWeight float64) error
	UpdatePurchaseShared(ctx context.Context, purchaseID uuid.UUID, isShared bool) error
}

// SettlementService define os casos de uso para o rateio doméstico, minimização de fluxo e emissão de Pix
type SettlementService interface {
	GetHouseholdBalance(ctx context.Context) (*domain.HouseholdBalanceView, error)
	CreateTransfer(ctx context.Context, req domain.CreateTransferRequest, operatorID *uuid.UUID) (*domain.SettlementTransfer, error)
	ListRecentTransfers(ctx context.Context, limit int) ([]domain.SettlementTransfer, error)
	UpdateUserSplitConfig(ctx context.Context, userID uuid.UUID, req domain.UpdateUserSplitConfigRequest) error
	UpdatePurchaseShared(ctx context.Context, purchaseID uuid.UUID, isShared bool) error
}
