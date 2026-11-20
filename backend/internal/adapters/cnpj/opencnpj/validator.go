package opencnpj

import (
	"strings"
	"unicode"
)

var (
	cnpjWeightFirst  = [12]int{5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
	cnpjWeightSecond = [13]int{6, 5, 4, 3, 2, 9, 8, 7, 6, 5, 4, 3, 2}
)

// CleanCNPJ extrai exclusivamente os dígitos numéricos da string de CNPJ informada.
func CleanCNPJ(raw string) string {
	var sb strings.Builder
	sb.Grow(14)
	for _, r := range raw {
		if unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

// ValidateCNPJ valida a estrutura e os dígitos verificadores (módulo 11) de um CNPJ brasileiro.
func ValidateCNPJ(raw string) bool {
	clean := CleanCNPJ(raw)
	if len(clean) != 14 {
		return false
	}

	// Rejeita sequências triviais de dígitos idênticos (ex: 00000000000000, 11111111111111)
	allSame := true
	firstChar := clean[0]
	for i := 1; i < 14; i++ {
		if clean[i] != firstChar {
			allSame = false
			break
		}
	}
	if allSame {
		return false
	}

	// 1º Dígito Verificador
	sum := 0
	for i := 0; i < 12; i++ {
		sum += int(clean[i]-'0') * cnpjWeightFirst[i]
	}
	rem := sum % 11
	expectedFirst := 0
	if rem >= 2 {
		expectedFirst = 11 - rem
	}
	if int(clean[12]-'0') != expectedFirst {
		return false
	}

	// 2º Dígito Verificador
	sum = 0
	for i := 0; i < 13; i++ {
		sum += int(clean[i]-'0') * cnpjWeightSecond[i]
	}
	rem = sum % 11
	expectedSecond := 0
	if rem >= 2 {
		expectedSecond = 11 - rem
	}
	if int(clean[13]-'0') != expectedSecond {
		return false
	}

	return true
}

// FormatCNPJ formata uma cadeia de 14 dígitos no padrão nacional 00.000.000/0000-00.
func FormatCNPJ(raw string) string {
	clean := CleanCNPJ(raw)
	if len(clean) != 14 {
		return raw
	}
	return clean[0:2] + "." + clean[2:5] + "." + clean[5:8] + "/" + clean[8:12] + "-" + clean[12:14]
}

// FormatCEP formata uma cadeia de 8 dígitos no padrão nacional 00000-000.
func FormatCEP(raw string) string {
	var sb strings.Builder
	for _, r := range raw {
		if unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	clean := sb.String()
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

// BuildFormattedAddress monta de forma legível e sem redundâncias o endereço a partir das partes retornadas.
func BuildFormattedAddress(tipoLogradouro, logradouro, numero, complemento, bairro, municipio, uf, cep string) string {
	var streetParts []string
	if t := strings.TrimSpace(tipoLogradouro); t != "" {
		streetParts = append(streetParts, toTitleCase(t))
	}
	if l := strings.TrimSpace(logradouro); l != "" {
		streetParts = append(streetParts, toTitleCase(l))
	}
	fullStreet := strings.Join(streetParts, " ")

	var lineParts []string
	if fullStreet != "" {
		num := strings.TrimSpace(numero)
		if num != "" && strings.ToUpper(num) != "S/N" && strings.ToUpper(num) != "SN" {
			lineParts = append(lineParts, fullStreet+", "+num)
		} else {
			lineParts = append(lineParts, fullStreet)
		}
	}

	if comp := strings.TrimSpace(complemento); comp != "" {
		lineParts = append(lineParts, comp)
	}

	if b := strings.TrimSpace(bairro); b != "" {
		lineParts = append(lineParts, toTitleCase(b))
	}

	cityUF := ""
	mun := toTitleCase(strings.TrimSpace(municipio))
	state := strings.ToUpper(strings.TrimSpace(uf))
	if mun != "" && state != "" {
		cityUF = mun + " - " + state
	} else if mun != "" {
		cityUF = mun
	} else if state != "" {
		cityUF = state
	}

	if cityUF != "" {
		lineParts = append(lineParts, cityUF)
	}

	if c := strings.TrimSpace(cep); c != "" {
		lineParts = append(lineParts, "CEP "+FormatCEP(c))
	}

	return strings.Join(lineParts, ", ")
}
