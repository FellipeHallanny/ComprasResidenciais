package domain_test

import (
	"testing"
	"time"

	"ComprasResidenciais/internal/core/domain"
)

func TestMonthBounds_UsesBusinessTimezone(t *testing.T) {
	domain.ConfigureAppTimezone("America/Sao_Paulo")
	loc := domain.AppLocation()

	// 01/12/2026 às 01:00 UTC ainda é 30/11/2026 às 22:00 BRT -> deve retornar novembro
	lateNovUTC := time.Date(2026, 12, 1, 1, 0, 0, 0, time.UTC)
	start, next := domain.MonthBounds(lateNovUTC)

	wantStartNov := time.Date(2026, 11, 1, 0, 0, 0, 0, loc)
	wantNextNov := time.Date(2026, 12, 1, 0, 0, 0, 0, loc)
	if !start.Equal(wantStartNov) || !next.Equal(wantNextNov) {
		t.Fatalf("MonthBounds(%v) = [%v, %v), want [%v, %v)", lateNovUTC, start, next, wantStartNov, wantNextNov)
	}

	// 03/12/2026 às 16:00 UTC (13:00 BRT) -> deve retornar [01/12 00:00 BRT, 01/01/2027 00:00 BRT)
	decRef := time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC)
	startDec, nextDec := domain.MonthBounds(decRef)

	wantStartDec := time.Date(2026, 12, 1, 0, 0, 0, 0, loc)
	wantNextDec := time.Date(2027, 1, 1, 0, 0, 0, 0, loc)
	if !startDec.Equal(wantStartDec) || !nextDec.Equal(wantNextDec) {
		t.Fatalf("MonthBounds(%v) = [%v, %v), want [%v, %v)", decRef, startDec, nextDec, wantStartDec, wantNextDec)
	}

	// Compra de 01/12/2026 normalizada ao meio-dia local (15:00 UTC) deve estar dentro de [startDec, nextDec)
	dec1Normalized := domain.NormalizeLegacyMidnightUTC(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC))
	if dec1Normalized.Before(startDec) || !dec1Normalized.Before(nextDec) {
		t.Fatalf("esperava nota normalizada de 01/12/2026 (%v) dentro de [%v, %v)", dec1Normalized, startDec, nextDec)
	}
}

func TestNormalizeLegacyMidnightUTC(t *testing.T) {
	domain.ConfigureAppTimezone("America/Sao_Paulo")
	loc := domain.AppLocation()

	legacy := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	got := domain.NormalizeLegacyMidnightUTC(legacy)
	want := time.Date(2026, 12, 1, 12, 0, 0, 0, loc)
	if !got.Equal(want) {
		t.Fatalf("NormalizeLegacyMidnightUTC(%v) = %v, want %v", legacy, got, want)
	}

	// Compra real feita às 21:30 BRT (00:30 UTC do dia seguinte) NÃO deve ser alterada
	realLateNight := time.Date(2026, 12, 2, 0, 30, 0, 0, time.UTC)
	if gotReal := domain.NormalizeLegacyMidnightUTC(realLateNight); !gotReal.Equal(realLateNight) {
		t.Fatalf("esperava timestamp real preservado (%v), obteve %v", realLateNight, gotReal)
	}
}

func TestParsePurchaseDate(t *testing.T) {
	domain.ConfigureAppTimezone("America/Sao_Paulo")
	loc := domain.AppLocation()
	fallback := time.Date(2026, 12, 3, 10, 0, 0, 0, loc)

	tests := []struct {
		name  string
		input string
		want  time.Time
	}{
		{
			name:  "date only ISO -> meio-dia BRT",
			input: "2026-12-01",
			want:  time.Date(2026, 12, 1, 12, 0, 0, 0, loc),
		},
		{
			name:  "date only pt-BR -> meio-dia BRT",
			input: "01/12/2026",
			want:  time.Date(2026, 12, 1, 12, 0, 0, 0, loc),
		},
		{
			name:  "legacy RFC3339 midnight UTC -> meio-dia BRT do mesmo dia UTC",
			input: "2026-12-01T00:00:00Z",
			want:  time.Date(2026, 12, 1, 12, 0, 0, 0, loc),
		},
		{
			name:  "date time without offset -> interpretado em BRT",
			input: "01/12/2026 01:30:00",
			want:  time.Date(2026, 12, 1, 1, 30, 0, 0, loc),
		},
		{
			name:  "RFC3339 with real time -> instante preservado",
			input: "2026-12-01T21:45:00-03:00",
			want:  time.Date(2026, 12, 1, 21, 45, 0, 0, loc),
		},
		{
			name:  "empty string -> fallback",
			input: "   ",
			want:  fallback,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := domain.ParsePurchaseDate(tt.input, fallback)
			if !got.Equal(tt.want) {
				t.Fatalf("ParsePurchaseDate(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}
