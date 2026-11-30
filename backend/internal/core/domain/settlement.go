package domain

import (
	"time"

	"github.com/google/uuid"
)

// SettlementTransfer representa um pagamento/amortização financeira efetuado entre dois moradores
type SettlementTransfer struct {
	ID              uuid.UUID  `json:"id"`
	FromUserID      uuid.UUID  `json:"from_user_id"`
	FromUserName    string     `json:"from_user_name"`
	ToUserID        uuid.UUID  `json:"to_user_id"`
	ToUserName      string     `json:"to_user_name"`
	Amount          float64    `json:"amount"`
	TransferredAt   time.Time  `json:"transferred_at"`
	PaymentMethod   string     `json:"payment_method"` // "PIX", "DINHEIRO", etc.
	TxID            string     `json:"tx_id,omitempty"`
	Notes           string     `json:"notes,omitempty"`
	CreatedByUserID *uuid.UUID `json:"created_by_user_id,omitempty"`
	CreatedAt       time.Time  `json:"created_at"`
}

// SuggestedTransfer representa uma transferência direta calculada pelo algoritmo Min-Cash-Flow para equilibrar as contas
type SuggestedTransfer struct {
	FromUserID   uuid.UUID `json:"from_user_id"`
	FromUserName string    `json:"from_user_name"`
	ToUserID     uuid.UUID `json:"to_user_id"`
	ToUserName   string    `json:"to_user_name"`
	Amount       float64   `json:"amount"`
	PixKey       string    `json:"pix_key"`
	PixKeyType   string    `json:"pix_key_type"`
	PixPayload   string    `json:"pix_payload"`
	PixQRCodeSVG string    `json:"pix_qr_code_svg,omitempty"`
}

// UserBalanceDetail consolida os valores detalhados de cada morador no ledger contínuo
type UserBalanceDetail struct {
	UserID          uuid.UUID `json:"user_id"`
	UserName        string    `json:"user_name"`
	SplitWeight     float64   `json:"split_weight"`
	SharePercentage float64   `json:"share_percentage"` // Percentual efetivo da casa (ex: 50.0%)
	TotalPaid       float64   `json:"total_paid"`       // Total em compras compartilhadas pagas pelo usuário
	FairShare       float64   `json:"fair_share"`       // Cota justa que este usuário deve assumir
	NetTransfers    float64   `json:"net_transfers"`    // Saldo de transferências: enviadas (+) menos recebidas (-)
	CurrentBalance  float64   `json:"current_balance"`  // Saldo líquido final (+ credor / - devedor)
	PixKey          string    `json:"pix_key,omitempty"`
	PixKeyType      string    `json:"pix_key_type,omitempty"`
	PixCity         string    `json:"pix_city,omitempty"`
}

// HouseholdBalanceView consolida a visão completa do SplitWise residencial
type HouseholdBalanceView struct {
	TotalSharedSpent   float64              `json:"total_shared_spent"`
	UserBalances       []UserBalanceDetail  `json:"user_balances"`
	SuggestedTransfers []SuggestedTransfer  `json:"suggested_transfers"`
	RecentTransfers    []SettlementTransfer `json:"recent_transfers"`
}

// CreateTransferRequest payload para registrar pagamento
type CreateTransferRequest struct {
	FromUserID    uuid.UUID `json:"from_user_id" binding:"required"`
	ToUserID      uuid.UUID `json:"to_user_id" binding:"required"`
	Amount        float64   `json:"amount" binding:"required,gt=0"`
	PaymentMethod string    `json:"payment_method"` // Default "PIX"
	TxID          string    `json:"tx_id"`
	Notes         string    `json:"notes"`
	TransferredAt string    `json:"transferred_at"` // RFC3339 opcional
}

// UpdateUserSplitConfigRequest payload para configurar chave Pix e peso de rateio
type UpdateUserSplitConfigRequest struct {
	PixKey      string  `json:"pix_key"`
	PixKeyType  string  `json:"pix_key_type"` // CPF, EMAIL, PHONE, EVP
	PixCity     string  `json:"pix_city"`
	SplitWeight float64 `json:"split_weight" binding:"required,gt=0"`
}

// TogglePurchaseSharedRequest payload para alternar flag compartilhada
type TogglePurchaseSharedRequest struct {
	IsShared bool `json:"is_shared"`
}
