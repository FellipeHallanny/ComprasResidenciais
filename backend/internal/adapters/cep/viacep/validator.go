package viacep

import (
	"strings"
	"unicode"
)

// CleanCEP extrai exclusivamente os dígitos numéricos da string de CEP informada.
func CleanCEP(raw string) string {
	var sb strings.Builder
	sb.Grow(8)
	for _, r := range raw {
		if unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// ValidateCEP valida se o CEP possui exatamente 8 dígitos numéricos válidos.
func ValidateCEP(raw string) bool {
	clean := CleanCEP(raw)
	return len(clean) == 8
}

// FormatCEP formata uma cadeia de 8 dígitos no padrão nacional 00000-000.
func FormatCEP(raw string) string {
	clean := CleanCEP(raw)
	if len(clean) != 8 {
		return raw
	}
	return clean[0:5] + "-" + clean[5:8]
}

// toTitleCase formata textos em Title Case respeitando preposições comuns em português.
func toTitleCase(s string) string {
	words := strings.Fields(s)
	for i, w := range words {
		lower := strings.ToLower(w)
		if i > 0 && (lower == "de" || lower == "da" || lower == "do" || lower == "das" || lower == "dos" || lower == "e") {
			words[i] = lower
			continue
		}
		runes := []rune(lower)
		if len(runes) > 0 {
			runes[0] = unicode.ToUpper(runes[0])
			words[i] = string(runes)
		}
	}
	return strings.Join(words, " ")
}

// BuildFormattedAddress monta de forma legível e sem redundâncias o endereço retornado pelo ViaCEP.
func BuildFormattedAddress(logradouro, complemento, bairro, localidade, uf, cep string) string {
	var parts []string

	if l := strings.TrimSpace(logradouro); l != "" {
		parts = append(parts, toTitleCase(l))
	}

	if c := strings.TrimSpace(complemento); c != "" {
		parts = append(parts, c)
	}

	if b := strings.TrimSpace(bairro); b != "" {
		parts = append(parts, toTitleCase(b))
	}

	cityUF := ""
	loc := toTitleCase(strings.TrimSpace(localidade))
	state := strings.ToUpper(strings.TrimSpace(uf))
	if loc != "" && state != "" {
		cityUF = loc + " - " + state
	} else if loc != "" {
		cityUF = loc
	} else if state != "" {
		cityUF = state
	}

	if cityUF != "" {
		parts = append(parts, cityUF)
	}

	if c := strings.TrimSpace(cep); c != "" {
		parts = append(parts, "CEP "+FormatCEP(c))
	}

	return strings.Join(parts, ", ")
}
