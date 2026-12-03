-- Normaliza registros legados salvos exatamente à meia-noite UTC (00:00:00+00)
-- para meio-dia em America/Sao_Paulo (15:00:00+00), evitando recuo de -1 dia
-- em consultas mensais (GetGlobalSummary) e na exibição em pt-BR.
-- Migração idempotente: registros já normalizados não possuem 00:00:00 UTC.

UPDATE purchases
SET purchased_at = ((purchased_at AT TIME ZONE 'UTC')::date + TIME '12:00:00') AT TIME ZONE 'America/Sao_Paulo'
WHERE EXTRACT(HOUR FROM purchased_at AT TIME ZONE 'UTC') = 0
  AND EXTRACT(MINUTE FROM purchased_at AT TIME ZONE 'UTC') = 0
  AND EXTRACT(SECOND FROM purchased_at AT TIME ZONE 'UTC') = 0;

UPDATE pantry_items
SET last_purchased_at = ((last_purchased_at AT TIME ZONE 'UTC')::date + TIME '12:00:00') AT TIME ZONE 'America/Sao_Paulo'
WHERE last_purchased_at IS NOT NULL
  AND EXTRACT(HOUR FROM last_purchased_at AT TIME ZONE 'UTC') = 0
  AND EXTRACT(MINUTE FROM last_purchased_at AT TIME ZONE 'UTC') = 0
  AND EXTRACT(SECOND FROM last_purchased_at AT TIME ZONE 'UTC') = 0;
