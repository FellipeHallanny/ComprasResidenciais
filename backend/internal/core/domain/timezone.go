package domain

import (
	"os"
	"strings"
	"sync"
	"time"
	_ "time/tzdata" // Embute base IANA para funcionar em Windows, Alpine e Scratch
)

const DefaultAppTimezone = "America/Sao_Paulo"

var (
	tzMu       sync.RWMutex
	appTZName  string
	appLoc     *time.Location
	tzInitOnce sync.Once
)

func initDefaultTimezone() {
	tzInitOnce.Do(func() {
		name := strings.TrimSpace(os.Getenv("APP_TIMEZONE"))
		if name == "" {
			name = DefaultAppTimezone
		}
		loc, resolved := loadAppLocation(name)
		tzMu.Lock()
		appLoc = loc
		appTZName = resolved
		tzMu.Unlock()
	})
}

func loadAppLocation(name string) (*time.Location, string) {
	trimmed := strings.TrimSpace(name)
	if trimmed != "" {
		if loc, err := time.LoadLocation(trimmed); err == nil {
			return loc, trimmed
		}
	}
	if loc, err := time.LoadLocation(DefaultAppTimezone); err == nil {
		return loc, DefaultAppTimezone
	}
	return time.FixedZone(DefaultAppTimezone, -3*3600), DefaultAppTimezone
}

// ConfigureAppTimezone define explicitamente a timezone de negócio da aplicação.
// Caso o nome seja vazio ou inválido, mantém o fallback America/Sao_Paulo.
func ConfigureAppTimezone(name string) {
	initDefaultTimezone()
	loc, resolved := loadAppLocation(name)
	tzMu.Lock()
	appLoc = loc
	appTZName = resolved
	tzMu.Unlock()
}

// AppLocation retorna o *time.Location configurado para regras de negócio e filtros mensais.
func AppLocation() *time.Location {
	initDefaultTimezone()
	tzMu.RLock()
	defer tzMu.RUnlock()
	return appLoc
}

// AppTimezoneName retorna o identificador IANA da timezone configurada (ex.: "America/Sao_Paulo").
func AppTimezoneName() string {
	initDefaultTimezone()
	tzMu.RLock()
	defer tzMu.RUnlock()
	return appTZName
}

// MonthBounds retorna o intervalo semiaberto [start, nextMonth) correspondente ao mês
// de referência na timezone de negócio da aplicação.
// Usar `purchased_at >= start AND purchased_at < nextMonth` evita bugs de precisão
// de nanossegundos vs microssegundos do PostgreSQL TIMESTAMPTZ e viradas de fuso.
func MonthBounds(ref time.Time) (start time.Time, nextMonth time.Time) {
	loc := AppLocation()
	if ref.IsZero() {
		ref = time.Now()
	}
	localRef := ref.In(loc)
	start = time.Date(localRef.Year(), localRef.Month(), 1, 0, 0, 0, 0, loc)
	nextMonth = start.AddDate(0, 1, 0)
	return start, nextMonth
}

// IsLegacyMidnightUTC indica se um timestamp representa exatamente 00:00:00.000000000 UTC,
// padrão gerado por clientes legados (`new Date("YYYY-MM-DD").toISOString()`) ou
// parsers date-only sem fuso horário.
func IsLegacyMidnightUTC(t time.Time) bool {
	if t.IsZero() {
		return false
	}
	u := t.UTC()
	return u.Hour() == 0 && u.Minute() == 0 && u.Second() == 0 && u.Nanosecond() == 0
}

// NormalizeLegacyMidnightUTC converte timestamps exatamente à meia-noite UTC para
// meio-dia na timezone de negócio (ex.: 12:00 BRT = 15:00 UTC) preservando o dia UTC original.
// Timestamps com horário real são retornados inalterados.
func NormalizeLegacyMidnightUTC(t time.Time) time.Time {
	if !IsLegacyMidnightUTC(t) {
		return t
	}
	u := t.UTC()
	return time.Date(u.Year(), u.Month(), u.Day(), 12, 0, 0, 0, AppLocation())
}

// ParseFlexibleDate interpreta ISO 8601 (RFC3339), data+hora local ou somente data
// (YYYY-MM-DD / DD/MM/YYYY) respeitando a timezone de negócio. Retorna ok=false se vazia ou inválida.
func ParseFlexibleDate(raw string) (time.Time, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, false
	}

	loc := AppLocation()

	for _, layout := range []string{time.RFC3339Nano, time.RFC3339} {
		if t, err := time.Parse(layout, trimmed); err == nil {
			return NormalizeLegacyMidnightUTC(t).In(loc), true
		}
	}

	dateTimeLayouts := []string{
		"2006-01-02T15:04:05",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"02/01/2006 15:04:05",
		"02/01/2006 15:04",
	}
	for _, layout := range dateTimeLayouts {
		if t, err := time.ParseInLocation(layout, trimmed, loc); err == nil {
			return t, true
		}
	}

	dateOnlyLayouts := []string{
		"2006-01-02",
		"02/01/2006",
	}
	for _, layout := range dateOnlyLayouts {
		if t, err := time.ParseInLocation(layout, trimmed, loc); err == nil {
			return time.Date(t.Year(), t.Month(), t.Day(), 12, 0, 0, 0, loc), true
		}
	}

	return time.Time{}, false
}

// ParsePurchaseDate faz o parse de datas retornadas por OCR/áudio (ISO 8601, data+hora local
// ou somente data) respeitando a timezone de negócio:
// - RFC3339 com offset explícito: preserva o instante real (normalizando meia-noite UTC legada).
// - Data+hora sem offset: interpreta diretamente na AppLocation (evitando deslocamento -3h).
// - Somente data (YYYY-MM-DD ou DD/MM/YYYY): fixa às 12:00:00 na AppLocation.
func ParsePurchaseDate(raw string, fallback time.Time) time.Time {
	if t, ok := ParseFlexibleDate(raw); ok {
		return t
	}
	return fallback
}
