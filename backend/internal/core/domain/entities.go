package domain

import (
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

// LegacyHouseholdID identifica a casa legada, dona dos dados anteriores a várias casas.
var LegacyHouseholdID = uuid.MustParse("00000000-0000-0000-0000-000000000001")

var (
	ErrUserNotFound     = errors.New("user not found")
	ErrLastAdmin        = errors.New("a casa precisa de pelo menos um admin com acesso: promova outro morador antes")
	ErrPurchaseNotFound = errors.New("purchase not found")
	ErrStoreNotFound    = errors.New("store not found")
	ErrProductNotFound  = errors.New("product not found")
	// ErrDuplicateFiscalKey: a mesma nota (chave de 44 dígitos) já foi lançada; lançar de novo cobraria em dobro no rateio
	ErrDuplicateFiscalKey = errors.New("esta nota fiscal já foi registrada no sistema")
	// ErrSefazNotImplemented indica que a consulta direta mTLS à SEFAZ ainda não foi implementada
	ErrSefazNotImplemented = errors.New("consulta direta via SEFAZ ainda não está disponível; envie foto ou PDF do cupom fiscal")
)

const (
	UserRoleAdmin  = "ADMIN"
	UserRoleMember = "MEMBER"
)

// User representa um morador da residência responsável por compras.
// Campos alinhados para minimizar bytes de padding e maximizar localidade de cache.
type User struct {
	CreatedAt        time.Time `json:"created_at"` // 24 bytes
	UpdatedAt        time.Time `json:"updated_at"` // 24 bytes
	ID               uuid.UUID `json:"id"`         // 16 bytes
	Name             string    `json:"name"`       // 16 bytes
	Email            string    `json:"email,omitempty"`
	Phone            string    `json:"phone,omitempty"`
	PasswordHash     string    `json:"-"`
	Role             string    `json:"role"`
	PixKey           string    `json:"pix_key,omitempty"`
	PixKeyType       string    `json:"pix_key_type,omitempty"`
	PixCity          string    `json:"pix_city,omitempty"`
	SplitWeight      float64   `json:"split_weight"`
	IsBlocked        bool      `json:"is_blocked"` // 1 byte + 7 bytes trailing padding
	TelegramChatID   *int64    `json:"telegram_chat_id,omitempty"`
	TelegramUsername string    `json:"telegram_username,omitempty"`
	HouseholdID      uuid.UUID `json:"-"` // casa do morador
}

// LoginRequest representa a requisição de login por e-mail e senha
type LoginRequest struct {
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required"`
}

// LoginResponse retorna o token JWT e os dados do usuário autenticado
type LoginResponse struct {
	Token string `json:"token"`
	User  User   `json:"user"`
}

// SetupAdminRequest representa o payload para registrar o primeiro administrador do sistema
type SetupAdminRequest struct {
	Name     string `json:"name" binding:"required"`
	Email    string `json:"email" binding:"required,email"`
	Password string `json:"password" binding:"required,min=6"`
}

// Store representa o estabelecimento comercial onde a compra ocorreu
type Store struct {
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CNPJ      string    `json:"cnpj,omitempty"`
	Address   string    `json:"address,omitempty"`
}

// PurchaseStatus indica se a compra é rascunho ou confirmada
type PurchaseStatus string

const (
	PurchaseStatusDraft     PurchaseStatus = "DRAFT"
	PurchaseStatusConfirmed PurchaseStatus = "CONFIRMED"
)

// PurchaseOrigin indica como a nota foi inserida
type PurchaseOrigin string

const (
	PurchaseOriginLLM      PurchaseOrigin = "LLM"
	PurchaseOriginSefaz    PurchaseOrigin = "SEFAZ"
	PurchaseOriginManual   PurchaseOrigin = "MANUAL"
	PurchaseOriginVoice    PurchaseOrigin = "VOICE"
	PurchaseOriginTelegram PurchaseOrigin = "TELEGRAM"
)

// Purchase representa a sessão ou nota fiscal de compra agrupada
type Purchase struct {
	PurchasedAt time.Time      `json:"purchased_at"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
	ID          uuid.UUID      `json:"id"`
	UserID      uuid.UUID      `json:"user_id"`
	StoreID     uuid.UUID      `json:"store_id"`
	TotalAmount float64        `json:"total_amount"`
	Discount    float64        `json:"discount"` // desconto no total da nota (R$)
	Status      PurchaseStatus `json:"status"`
	Origin      PurchaseOrigin `json:"origin"`
	FiscalKey   string         `json:"fiscal_key,omitempty"`
	IsShared    bool           `json:"is_shared"`
	Items       []PurchaseItem `json:"items,omitempty"`
}

// CanonicalProduct representa um produto abstrato unificado semanticamente
type CanonicalProduct struct {
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
	ID        uuid.UUID       `json:"id"`
	Name      string          `json:"name"`      // ex: "Arroz Branco"
	Category  string          `json:"category"`  // ex: "Grãos"
	BaseUnit  string          `json:"base_unit"` // "kg", "L", "un"
	Embedding pgvector.Vector `json:"-"`         // vetor float32 para busca semântica
}

// PurchaseItem representa cada item registrado em uma nota de compra
type PurchaseItem struct {
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
	ID                   uuid.UUID  `json:"id"`
	PurchaseID           uuid.UUID  `json:"purchase_id"`
	CanonicalProductID   *uuid.UUID `json:"canonical_product_id,omitempty"`
	CanonicalProductName string     `json:"canonical_product_name,omitempty"` // nome do produto canônico vinculado (somente leitura)
	SkipAutoMatch        bool       `json:"skip_auto_match,omitempty"`        // true quando o usuário desvincula manualmente para criar produto próprio
	RawDescription       string     `json:"raw_description"`                  // ex: "ARROZ TIPO 1 TJ 5KG"
	PackageUnit          string     `json:"package_unit"`                     // ex: "kg", "g", "L", "ml", "un"
	Quantity             float64    `json:"quantity"`                         // ex: 1.0 (pacote)
	PackageSize          float64    `json:"package_size"`                     // ex: 5.0 (tamanho contido no pacote)
	TotalUnits           float64    `json:"total_units"`                      // ex: 5.0 (em kg ou L)
	TotalPrice           float64    `json:"total_price"`                      // ex: 23.90
	UnitPrice            float64    `json:"unit_price"`                       // TotalPrice / Quantity (ex: 23.90/un)
	NormalizedPrice      float64    `json:"normalized_price"`                 // TotalPrice / TotalUnits (ex: 4.78/kg)
	Discount             float64    `json:"discount"`                         // desconto aplicado ao item (R$)
}

func (item *PurchaseItem) NormalizeUnits() error {
	if item.TotalPrice < 0 {
		return errors.New("total_price cannot be negative")
	}
	if item.Discount < 0 {
		return errors.New("discount cannot be negative")
	}
	if item.Quantity <= 0 {
		item.Quantity = 1.0
	}
	if item.PackageSize <= 0 {
		item.PackageSize = 1.0
	}

	unit := strings.ToLower(strings.TrimSpace(item.PackageUnit))
	var baseMultiplier float64

	switch unit {
	case "kg", "quilo", "kilo":
		baseMultiplier = 1.0
		item.PackageUnit = "kg"
	case "g", "grama", "gr":
		baseMultiplier = 0.001
		item.PackageUnit = "kg"
	case "l", "litro", "lt":
		baseMultiplier = 1.0
		item.PackageUnit = "L"
	case "ml", "mililitro":
		baseMultiplier = 0.001
		item.PackageUnit = "L"
	case "un", "unidade", "und", "pct", "pacote", "cx", "caixa":
		baseMultiplier = 1.0
		item.PackageUnit = "un"
	case "dz", "duzia", "dúzia":
		baseMultiplier = 12.0 // preço por ovo/unidade, comparável com itens vendidos em "un"
		item.PackageUnit = "un"
	default:
		baseMultiplier = 1.0
		item.PackageUnit = "un"
	}

	// g/ml: converte o tamanho para a unidade base (kg/L); sem isso "800 g" seria regravado como "800 kg".
	if baseMultiplier == 0.001 {
		item.PackageSize /= 1000
		baseMultiplier = 1.0
	}

	item.TotalUnits = item.Quantity * item.PackageSize * baseMultiplier

	effectivePrice := item.TotalPrice - item.Discount
	if effectivePrice < 0 {
		effectivePrice = 0
	}

	if item.Quantity > 0 {
		item.UnitPrice = effectivePrice / item.Quantity
	} else {
		item.UnitPrice = effectivePrice
	}

	if item.TotalUnits > 0 {
		item.NormalizedPrice = effectivePrice / item.TotalUnits
	} else {
		item.NormalizedPrice = effectivePrice
	}

	return nil
}

type AudioIntentType string

const (
	AudioIntentPurchase     AudioIntentType = "PURCHASE"
	AudioIntentShoppingList AudioIntentType = "SHOPPING_LIST"
	AudioIntentUnknown      AudioIntentType = "UNKNOWN"
)

type ParsedAudioItem struct {
	RawDescription string  `json:"raw_description"`
	Quantity       float64 `json:"quantity"`
	PackageSize    float64 `json:"package_size"`
	PackageUnit    string  `json:"package_unit"`
	TotalPrice     float64 `json:"total_price"`
}

type ParsedAudioIntent struct {
	Intent            AudioIntentType   `json:"intent"`
	StoreName         string            `json:"store_name,omitempty"`
	DateMentioned     bool              `json:"date_mentioned"`
	PurchasedAt       time.Time         `json:"purchased_at,omitempty"`
	TotalAmount       float64           `json:"total_amount,omitempty"`
	Items             []ParsedAudioItem `json:"items,omitempty"`
	ShoppingListItems []string          `json:"shopping_list_items,omitempty"`
	Transcript        string            `json:"transcript,omitempty"`
	ClarificationNote string            `json:"clarification_note,omitempty"`
}

// ValidateFiscalKey valida se a chave de acesso da NF-e / NFC-e brasileira é válida:
// 1. Deve conter exatamente 44 dígitos numéricos
// 2. Não pode ser sequência trivial repetida (ex: todos zeros)
// 3. Código da UF inicial deve corresponder a uma unidade federativa válida do IBGE
// 4. Mês de emissão deve estar entre 01 e 12
// 5. O dígito verificador final (posição 44) deve corresponder ao cálculo módulo 11
//
// OTIMIZAÇÃO: Utiliza buffer na stack [44]byte para validação direta, resultando em
// 0 allocs/op (zero heap allocation) mesmo sob alto volume de requisições.
func ValidateFiscalKey(key string) bool {
	var buf [44]byte
	count := 0

	for i := 0; i < len(key); i++ {
		c := key[i]
		if c >= '0' && c <= '9' {
			if count >= 44 {
				return false // Ultrapassou 44 dígitos
			}
			buf[count] = c
			count++
		}
	}

	if count != 44 {
		return false
	}

	// Rejeita sequências repetidas triviais (ex: 44 zeros ou 44 uns)
	allSame := true
	for i := 1; i < 44; i++ {
		if buf[i] != buf[0] {
			allSame = false
			break
		}
	}
	if allSame {
		return false
	}

	// Validação de código de UF (IBGE)
	uf := string(buf[:2])
	switch uf {
	case "11", "12", "13", "14", "15", "16", "17",
		"21", "22", "23", "24", "25", "26", "27", "28", "29",
		"31", "32", "33", "35",
		"41", "42", "43",
		"50", "51", "52", "53":
		// UF válida
	default:
		return false
	}

	// Validação de mês de emissão (01 a 12)
	month := int(buf[4]-'0')*10 + int(buf[5]-'0')
	if month < 1 || month > 12 {
		return false
	}

	expectedDV := int(buf[43] - '0')

	sum := 0
	weight := 2
	for i := 42; i >= 0; i-- {
		digit := int(buf[i] - '0')
		sum += digit * weight
		weight++
		if weight > 9 {
			weight = 2
		}
	}

	mod := sum % 11
	calculatedDV := 0
	if mod > 1 {
		calculatedDV = 11 - mod
	}

	return calculatedDV == expectedDV
}

// PantryItemStatus indica o nível atual do estoque do produto na residência
type PantryItemStatus string

const (
	PantryStatusInStock    PantryItemStatus = "IN_STOCK"
	PantryStatusRunningLow PantryItemStatus = "RUNNING_LOW"
	PantryStatusOutOfStock PantryItemStatus = "OUT_OF_STOCK"
)

// PantryItem representa o estado e a previsão de consumo de um item na despensa da residência
type PantryItem struct {
	CreatedAt            time.Time        `json:"created_at"`
	UpdatedAt            time.Time        `json:"updated_at"`
	LastPurchasedAt      *time.Time       `json:"last_purchased_at,omitempty"`
	PredictedDepletionAt *time.Time       `json:"predicted_depletion_at,omitempty"`
	LastAlertedAt        *time.Time       `json:"last_alerted_at,omitempty"`
	ManualOverrideAt     *time.Time       `json:"manual_override_at,omitempty"`
	AvgCycleDays         *float64         `json:"avg_cycle_days,omitempty"`
	DailyConsumptionRate *float64         `json:"daily_consumption_rate,omitempty"`
	LastPurchaseQuantity *float64         `json:"last_purchase_quantity,omitempty"`
	ID                   uuid.UUID        `json:"id"`
	CanonicalProductID   uuid.UUID        `json:"canonical_product_id"`
	Status               PantryItemStatus `json:"status"`
	AlertThresholdDays   int              `json:"alert_threshold_days"`
	IsMonitored          bool             `json:"is_monitored"`
}

// DaysRemaining calcula quantos dias restam até a data prevista de esgotamento.
// Retorna nil se não houver previsão de término.
func (p *PantryItem) DaysRemaining(now time.Time) *int {
	if p.PredictedDepletionAt == nil {
		return nil
	}
	diff := p.PredictedDepletionAt.Sub(now)
	days := int(diff.Hours() / 24)
	return &days
}

// EvaluateStatus avalia o status adequado do estoque com base na data prevista de término
// respeitando override manual recente ou atualizando conforme o tempo transcorrido.
func (p *PantryItem) EvaluateStatus(now time.Time) PantryItemStatus {
	// Se houver override manual e não tiver havido nova compra posterior ao override, mantém status manual
	if p.ManualOverrideAt != nil && p.LastPurchasedAt != nil && p.ManualOverrideAt.After(*p.LastPurchasedAt) {
		return p.Status
	}

	days := p.DaysRemaining(now)
	if days == nil {
		if p.Status == "" {
			return PantryStatusInStock
		}
		return p.Status
	}

	if *days <= 0 {
		return PantryStatusOutOfStock
	}
	threshold := p.AlertThresholdDays
	if threshold <= 0 {
		threshold = 3
	}
	if *days <= threshold {
		return PantryStatusRunningLow
	}
	return PantryStatusInStock
}
