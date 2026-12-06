package services

import (
	"fmt"
	"strings"
	"unicode"
)

// BRCodeParams parâmetros necessários para emissão de um Pix Copia e Cola / BR Code EMVCo
type BRCodeParams struct {
	PixKey     string  // Chave Pix do credor (CPF, CNPJ, E-mail, Celular ou Chave Aleatória EVP)
	PixKeyType string  // Tipo da chave (CPF, CNPJ, PHONE, EMAIL, EVP) para normalização Bacen
	Name       string  // Nome do recebedor (até 25 caracteres)
	City       string  // Cidade do recebedor (até 15 caracteres)
	Amount     float64 // Valor em Reais (ex: 200.00)
	TxID       string  // Identificador da transação (opcional, default: "***")
}

// maxPixKeyBytes limita a subtag 01 para garantir que a tag 26 não ultrapasse 99 bytes no padrão TLV (%02d).
const maxPixKeyBytes = 77

// normalizePixKey adequa CPF/CNPJ/telefone ao formato exigido pelo BR Code do Banco Central.
func normalizePixKey(rawKey, keyType string) string {
	key := strings.TrimSpace(rawKey)
	if key == "" {
		return ""
	}
	digitsOnly := func(s string) string {
		var b strings.Builder
		for _, r := range s {
			if r >= '0' && r <= '9' {
				b.WriteRune(r)
			}
		}
		return b.String()
	}

	switch strings.ToUpper(strings.TrimSpace(keyType)) {
	case "CPF", "CNPJ":
		return digitsOnly(key)
	case "PHONE":
		d := digitsOnly(key)
		if d == "" {
			return ""
		}
		if len(d) == 10 || len(d) == 11 {
			return "+55" + d
		}
		return "+" + d
	case "EMAIL":
		return strings.ToLower(key)
	default:
		return key
	}
}

// GeneratePixBRCode gera o payload padrão EMVCo BR Code (Pix Copia e Cola) regulamentado pelo Banco Central do Brasil
func GeneratePixBRCode(params BRCodeParams) string {
	key := normalizePixKey(params.PixKey, params.PixKeyType)
	if key == "" || len(key) > maxPixKeyBytes {
		return ""
	}

	name := sanitizeString(params.Name, 25)
	if name == "" {
		name = "RESIDENCIA"
	}

	city := sanitizeString(params.City, 15)
	if city == "" {
		city = "SAO PAULO"
	}

	txID := sanitizeAlphanumeric(params.TxID, 25)
	if txID == "" {
		txID = "***"
	}

	var sb strings.Builder

	// Tag 00: Payload Format Indicator (versão '01')
	sb.WriteString(formatTLV("00", "01"))

	// Tag 26: Merchant Account Information - Pix
	subtag00 := formatTLV("00", "br.gov.bcb.pix")
	subtag01 := formatTLV("01", key)
	tag26Value := subtag00 + subtag01
	sb.WriteString(formatTLV("26", tag26Value))

	// Tag 52: Merchant Category Code (0000 padrão)
	sb.WriteString(formatTLV("52", "0000"))

	// Tag 53: Transaction Currency (986 = BRL ISO 4217)
	sb.WriteString(formatTLV("53", "986"))

	// Tag 54: Transaction Amount (apenas se amount > 0)
	if params.Amount > 0 {
		amountStr := fmt.Sprintf("%.2f", params.Amount)
		sb.WriteString(formatTLV("54", amountStr))
	}

	// Tag 58: Country Code (BR)
	sb.WriteString(formatTLV("58", "BR"))

	// Tag 59: Merchant Name
	sb.WriteString(formatTLV("59", name))

	// Tag 60: Merchant City
	sb.WriteString(formatTLV("60", city))

	// Tag 62: Additional Data Field (TxID)
	subtagTxID := formatTLV("05", txID)
	sb.WriteString(formatTLV("62", subtagTxID))

	// Tag 63: CRC16 Checksum
	// Inclui a tag 63 e o comprimento 04 para o cálculo do checksum
	sb.WriteString("6304")

	payloadWithoutCRC := sb.String()
	crc := CalculateCRC16(payloadWithoutCRC)

	return payloadWithoutCRC + crc
}

// formatTLV formata campo no padrão Tag-Length-Value
func formatTLV(tag string, value string) string {
	return fmt.Sprintf("%s%02d%s", tag, len(value), value)
}

// CalculateCRC16 calcula o checksum CCITT (polinômio 0x1021, valor inicial 0xFFFF)
func CalculateCRC16(payload string) string {
	crc := uint16(0xFFFF)
	polynomial := uint16(0x1021)

	for i := 0; i < len(payload); i++ {
		crc ^= uint16(payload[i]) << 8
		for j := 0; j < 8; j++ {
			if (crc & 0x8000) != 0 {
				crc = (crc << 1) ^ polynomial
			} else {
				crc = crc << 1
			}
		}
	}

	return fmt.Sprintf("%04X", crc)
}

// sanitizeString remove acentuações e caracteres especiais para compatibilidade com o padrão ASCII Bacen
func sanitizeString(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		switch r {
		case 'á', 'à', 'ã', 'â', 'ä', 'Á', 'À', 'Ã', 'Â', 'Ä':
			b.WriteRune('A')
		case 'é', 'è', 'ê', 'ë', 'É', 'È', 'Ê', 'Ë':
			b.WriteRune('E')
		case 'í', 'ì', 'î', 'ï', 'Í', 'Ì', 'Î', 'Ï':
			b.WriteRune('I')
		case 'ó', 'ò', 'õ', 'ô', 'ö', 'Ó', 'Ò', 'Õ', 'Ô', 'Ö':
			b.WriteRune('O')
		case 'ú', 'ù', 'û', 'ü', 'Ú', 'Ù', 'Û', 'Ü':
			b.WriteRune('U')
		case 'ç', 'Ç':
			b.WriteRune('C')
		default:
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' || r == '-' || r == '.' {
				b.WriteRune(unicode.ToUpper(r))
			}
		}
	}
	res := b.String()
	if len(res) > maxLen {
		res = res[:maxLen]
	}
	return strings.TrimSpace(res)
}

// sanitizeAlphanumeric permite apenas letras maiúsculas e números
func sanitizeAlphanumeric(s string, maxLen int) string {
	s = strings.TrimSpace(s)
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	res := b.String()
	if len(res) > maxLen {
		res = res[:maxLen]
	}
	return res
}
