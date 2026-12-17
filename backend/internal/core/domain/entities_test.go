package domain_test

import (
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"
)

func TestPurchaseItem_NormalizeUnits_Kilograms(t *testing.T) {
	// Exemplo: 1 pacote de 5kg por R$ 23,95 -> R$ 4,79 / kg
	item := domain.PurchaseItem{
		RawDescription: "ARROZ TIPO 1 TJ 5KG",
		Quantity:       1.0,
		PackageSize:    5.0,
		PackageUnit:    "kg",
		TotalPrice:     23.95,
	}

	err := item.NormalizeUnits()
	if err != nil {
		t.Fatalf("NormalizeUnits returned error: %v", err)
	}

	if item.TotalUnits != 5.0 {
		t.Errorf("expected TotalUnits 5.0, got %f", item.TotalUnits)
	}

	expectedNormalized := 23.95 / 5.0
	if item.NormalizedPrice != expectedNormalized {
		t.Errorf("expected NormalizedPrice %f, got %f", expectedNormalized, item.NormalizedPrice)
	}
}

func TestPurchaseItem_NormalizeUnits_GramsConversion(t *testing.T) {
	// Exemplo: 5 pacotes de 1000g (1kg) por R$ 29,00 -> R$ 5,80 / kg
	item := domain.PurchaseItem{
		RawDescription: "ARROZ PARBOILIZADO 1000G",
		Quantity:       5.0,
		PackageSize:    1000.0,
		PackageUnit:    "g",
		TotalPrice:     29.00,
	}

	err := item.NormalizeUnits()
	if err != nil {
		t.Fatalf("NormalizeUnits returned error: %v", err)
	}

	if item.PackageUnit != "kg" {
		t.Errorf("expected PackageUnit normalized to 'kg', got '%s'", item.PackageUnit)
	}

	if item.TotalUnits != 5.0 {
		t.Errorf("expected TotalUnits 5.0kg, got %f", item.TotalUnits)
	}

	if item.NormalizedPrice != 5.80 {
		t.Errorf("expected NormalizedPrice 5.80, got %f", item.NormalizedPrice)
	}
}

func TestPurchaseItem_NormalizeUnits_GramsConvertsPackageSizeAndIsIdempotent(t *testing.T) {
	item := domain.PurchaseItem{Quantity: 1, PackageSize: 800, PackageUnit: "g", TotalPrice: 5.92}

	for i := 0; i < 2; i++ { // regravar uma compra já normalizada não pode converter de novo
		if err := item.NormalizeUnits(); err != nil {
			t.Fatalf("NormalizeUnits returned error: %v", err)
		}
		if item.PackageUnit != "kg" || item.PackageSize != 0.8 {
			t.Fatalf("passada %d: esperava 0.8 kg, veio %v %s", i+1, item.PackageSize, item.PackageUnit)
		}
		if item.NormalizedPrice < 7.39 || item.NormalizedPrice > 7.41 {
			t.Fatalf("passada %d: esperava ~7.40/kg, veio %f", i+1, item.NormalizedPrice)
		}
	}
}

func TestPurchaseItem_NormalizeUnits_MillilitersConversion(t *testing.T) {
	// Exemplo: 12 caixas de Leite 1000ml por R$ 48,00 -> R$ 4,00 / L
	item := domain.PurchaseItem{
		RawDescription: "LEITE INTEGRAL 1000ML",
		Quantity:       12.0,
		PackageSize:    1000.0,
		PackageUnit:    "ml",
		TotalPrice:     48.00,
	}

	err := item.NormalizeUnits()
	if err != nil {
		t.Fatalf("NormalizeUnits returned error: %v", err)
	}

	if item.PackageUnit != "L" {
		t.Errorf("expected PackageUnit normalized to 'L', got '%s'", item.PackageUnit)
	}

	if item.TotalUnits != 12.0 {
		t.Errorf("expected TotalUnits 12.0L, got %f", item.TotalUnits)
	}

	if item.NormalizedPrice != 4.00 {
		t.Errorf("expected NormalizedPrice 4.00, got %f", item.NormalizedPrice)
	}
}

func TestValidateFiscalKey(t *testing.T) {
	// Chave real válida com DV 8 (UF 35 = SP, 24 = 2024, 01 = Janeiro)
	validKey := "35240100000000000000650010000000011000000018"
	if !domain.ValidateFiscalKey(validKey) {
		t.Errorf("expected validKey %s to be valid", validKey)
	}

	// Chave com formatação / espaços deve ser aceita
	formattedKey := "3524 0100 0000 0000 0000 6500 1000 0000 0110 0000 0018"
	if !domain.ValidateFiscalKey(formattedKey) {
		t.Errorf("expected formattedKey %s to be valid", formattedKey)
	}

	// Dígito verificador incorreto (DV alterado para 9)
	invalidDV := "35240100000000000000650010000000011000000019"
	if domain.ValidateFiscalKey(invalidDV) {
		t.Errorf("expected invalidDV %s to be rejected", invalidDV)
	}

	// Sequência com tamanho diferente de 44
	shortKey := "352401000000000000006500100000000110000000"
	if domain.ValidateFiscalKey(shortKey) {
		t.Errorf("expected shortKey %s to be rejected", shortKey)
	}

	// Sequência de zeros repetidos
	allZeros := "00000000000000000000000000000000000000000000"
	if domain.ValidateFiscalKey(allZeros) {
		t.Errorf("expected allZeros to be rejected")
	}

	// UF inexistente (ex: 99)
	invalidUF := "99240100000000000000650010000000011000000018"
	if domain.ValidateFiscalKey(invalidUF) {
		t.Errorf("expected invalidUF to be rejected")
	}

	// Mês inválido (ex: mês 13)
	invalidMonth := "35241300000000000000650010000000011000000018"
	if domain.ValidateFiscalKey(invalidMonth) {
		t.Errorf("expected invalidMonth to be rejected")
	}
}

func BenchmarkValidateFiscalKey(b *testing.B) {
	key := "3524 0100 0000 0000 0000 6500 1000 0000 0110 0000 0018"
	for b.Loop() {
		_ = domain.ValidateFiscalKey(key)
	}
}

func TestPantryItem_DaysRemaining(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

	// Sem data prevista
	p1 := domain.PantryItem{}
	if p1.DaysRemaining(now) != nil {
		t.Errorf("expected nil days remaining when PredictedDepletionAt is nil")
	}

	// 5 dias restantes no futuro
	futureDate := now.Add(5 * 24 * time.Hour)
	p2 := domain.PantryItem{PredictedDepletionAt: &futureDate}
	days := p2.DaysRemaining(now)
	if days == nil || *days != 5 {
		t.Errorf("expected 5 days remaining, got %v", days)
	}

	// Data no passado (-2 dias)
	pastDate := now.Add(-2 * 24 * time.Hour)
	p3 := domain.PantryItem{PredictedDepletionAt: &pastDate}
	pastDays := p3.DaysRemaining(now)
	if pastDays == nil || *pastDays != -2 {
		t.Errorf("expected -2 days remaining, got %v", pastDays)
	}
}

func TestPantryItem_EvaluateStatus(t *testing.T) {
	now := time.Date(2026, 11, 17, 12, 0, 0, 0, time.UTC)

	// Caso 1: Mais de 3 dias de margem -> IN_STOCK
	dateComfortable := now.Add(10 * 24 * time.Hour)
	item1 := domain.PantryItem{
		PredictedDepletionAt: &dateComfortable,
		AlertThresholdDays:   3,
	}
	if status := item1.EvaluateStatus(now); status != domain.PantryStatusInStock {
		t.Errorf("expected IN_STOCK, got %s", status)
	}

	// Caso 2: 2 dias restantes (<= 3) -> RUNNING_LOW
	dateLow := now.Add(2 * 24 * time.Hour)
	item2 := domain.PantryItem{
		PredictedDepletionAt: &dateLow,
		AlertThresholdDays:   3,
	}
	if status := item2.EvaluateStatus(now); status != domain.PantryStatusRunningLow {
		t.Errorf("expected RUNNING_LOW, got %s", status)
	}

	// Caso 3: 0 dias restantes (venceu hoje ou já passou) -> OUT_OF_STOCK
	dateExpired := now.Add(-1 * 24 * time.Hour)
	item3 := domain.PantryItem{
		PredictedDepletionAt: &dateExpired,
		AlertThresholdDays:   3,
	}
	if status := item3.EvaluateStatus(now); status != domain.PantryStatusOutOfStock {
		t.Errorf("expected OUT_OF_STOCK, got %s", status)
	}

	// Caso 4: Override manual posterior à última compra
	lastPurchased := now.Add(-5 * 24 * time.Hour)
	overrideTime := now.Add(-1 * 24 * time.Hour) // depois da compra
	item4 := domain.PantryItem{
		PredictedDepletionAt: &dateComfortable,
		LastPurchasedAt:      &lastPurchased,
		ManualOverrideAt:     &overrideTime,
		Status:               domain.PantryStatusOutOfStock, // forçado pelo usuário
	}
	if status := item4.EvaluateStatus(now); status != domain.PantryStatusOutOfStock {
		t.Errorf("expected manual override status OUT_OF_STOCK, got %s", status)
	}
}

func TestPurchaseItem_NormalizeUnits_Dozen(t *testing.T) {
	item := domain.PurchaseItem{RawDescription: "OVOS", Quantity: 2, PackageSize: 1, PackageUnit: "dz", TotalPrice: 24}
	if err := item.NormalizeUnits(); err != nil {
		t.Fatal(err)
	}
	if item.PackageUnit != "un" || item.TotalUnits != 24 {
		t.Fatalf("2 dúzias deveriam virar 24 un, veio %.2f %s", item.TotalUnits, item.PackageUnit)
	}
}
