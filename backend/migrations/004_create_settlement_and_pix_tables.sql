-- Migration: 004_create_settlement_and_pix_tables.sql
-- Descrição: Adiciona suporte ao SplitWise Residencial (rateio de despesas, chave Pix e transferências entre moradores)

-- 1. Campos de Chave Pix, Cidade e Peso de Rateio no perfil dos moradores
ALTER TABLE household_users 
ADD COLUMN IF NOT EXISTS pix_key VARCHAR(255) NOT NULL DEFAULT '',
ADD COLUMN IF NOT EXISTS pix_key_type VARCHAR(20) NOT NULL DEFAULT 'CPF',
ADD COLUMN IF NOT EXISTS pix_city VARCHAR(100) NOT NULL DEFAULT 'FORTALEZA',
ADD COLUMN IF NOT EXISTS split_weight NUMERIC(5, 2) NOT NULL DEFAULT 1.00;

-- 2. Flag de Compra Compartilhada da Casa (padrão TRUE; se FALSE, não entra no rateio comum)
ALTER TABLE purchases 
ADD COLUMN IF NOT EXISTS is_shared BOOLEAN NOT NULL DEFAULT TRUE;

CREATE INDEX IF NOT EXISTS idx_purchases_is_shared ON purchases(is_shared);

-- 3. Tabela de Transferências e Pagamentos de Liquidação entre Moradores
CREATE TABLE IF NOT EXISTS settlement_transfers (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    from_user_id UUID NOT NULL REFERENCES household_users(id) ON DELETE RESTRICT,
    to_user_id UUID NOT NULL REFERENCES household_users(id) ON DELETE RESTRICT,
    amount NUMERIC(12, 2) NOT NULL CHECK (amount > 0),
    transferred_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT CURRENT_TIMESTAMP,
    payment_method VARCHAR(30) NOT NULL DEFAULT 'PIX',
    tx_id VARCHAR(100) NOT NULL DEFAULT '',
    notes TEXT NOT NULL DEFAULT '',
    created_by_user_id UUID REFERENCES household_users(id) ON DELETE SET NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP
);

CREATE INDEX IF NOT EXISTS idx_settlement_transfers_from_user ON settlement_transfers(from_user_id);
CREATE INDEX IF NOT EXISTS idx_settlement_transfers_to_user ON settlement_transfers(to_user_id);
CREATE INDEX IF NOT EXISTS idx_settlement_transfers_transferred_at ON settlement_transfers(transferred_at DESC);
