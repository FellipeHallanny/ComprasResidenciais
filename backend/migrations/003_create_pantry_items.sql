-- Migração 003: Tabela de Despensa Inteligente & Previsão de Reabastecimento (Pantry Predictor)
CREATE TABLE IF NOT EXISTS pantry_items (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    canonical_product_id UUID NOT NULL REFERENCES canonical_products(id) ON DELETE CASCADE,
    is_monitored BOOLEAN NOT NULL DEFAULT true,
    status VARCHAR(20) NOT NULL DEFAULT 'IN_STOCK', -- 'IN_STOCK', 'RUNNING_LOW', 'OUT_OF_STOCK'
    avg_cycle_days NUMERIC(8, 2) DEFAULT NULL,
    daily_consumption_rate NUMERIC(10, 4) DEFAULT NULL, -- volume normalizado consumido por dia
    last_purchased_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
    last_purchase_quantity NUMERIC(10, 3) DEFAULT NULL,
    predicted_depletion_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
    alert_threshold_days INT NOT NULL DEFAULT 3,
    last_alerted_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
    manual_override_at TIMESTAMP WITH TIME ZONE DEFAULT NULL,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP,
    CONSTRAINT uq_pantry_canonical_product UNIQUE (canonical_product_id)
);

CREATE INDEX IF NOT EXISTS idx_pantry_status ON pantry_items (status);
CREATE INDEX IF NOT EXISTS idx_pantry_predicted_depletion ON pantry_items (predicted_depletion_at) WHERE is_monitored = true;
