package services

import (
	"strings"
	"testing"
)

func TestCalculateCRC16(t *testing.T) {
	// Exemplo padrão do BACEN:
	// Payload sem o CRC terminando com "6304"
	payload := "00020126360014br.gov.bcb.pix0114+55119999999995204000053039865406200.005802BR5913JOAO DA SILVA6009SAO PAULO62070503***6304"
	crc := CalculateCRC16(payload)
	if len(crc) != 4 {
		t.Fatalf("esperado CRC16 com 4 caracteres, obtido %s", crc)
	}

	// Verifica se é hexadecimal maiúsculo
	for _, c := range crc {
		if !((c >= '0' && c <= '9') || (c >= 'A' && c <= 'F')) {
			t.Fatalf("caractere inválido no CRC16: %c", c)
		}
	}
}

func TestGeneratePixBRCode(t *testing.T) {
	params := BRCodeParams{
		PixKey: "test@example.com",
		Name:   "João da Silva & Cia",
		City:   "São Paulo",
		Amount: 200.00,
		TxID:   "SPLIT123",
	}

	brCode := GeneratePixBRCode(params)

	if !strings.HasPrefix(brCode, "000201") {
		t.Errorf("deve iniciar com tag 000201, obtido: %s", brCode)
	}
	if !strings.Contains(brCode, "br.gov.bcb.pix") {
		t.Errorf("deve conter identificador de conta br.gov.bcb.pix")
	}
	if !strings.Contains(brCode, "test@example.com") {
		t.Errorf("deve conter chave Pix fornecida")
	}
	if !strings.Contains(brCode, "5406200.00") {
		t.Errorf("deve conter valor formatado 5406200.00, obtido: %s", brCode)
	}
	if !strings.Contains(brCode, "5802BR") {
		t.Errorf("deve conter país 5802BR")
	}
	if !strings.Contains(brCode, "SAO PAULO") {
		t.Errorf("deve sanitizar a cidade sem acentos")
	}
	if !strings.Contains(brCode, "SPLIT123") {
		t.Errorf("deve conter o TxID sanitizado")
	}

	// Comprimento mínimo de um BR Code Pix
	if len(brCode) < 80 {
		t.Errorf("BR Code muito curto: %d caracteres", len(brCode))
	}
}

func TestSanitizeString(t *testing.T) {
	input := "Álvaro José de Alcântara & Irmãos Ltda."
	expected := "ALVARO JOSE DE ALCANTARA"
	res := sanitizeString(input, 25)
	if !strings.HasPrefix(res, expected[:15]) {
		t.Errorf("esperado início com %s, obtido %s", expected[:15], res)
	}
	if len(res) > 25 {
		t.Errorf("res não pode exceder 25 caracteres, tem %d", len(res))
	}
}

func TestGeneratePixBRCode_NormalizesKeysAndEnforcesMaxLength(t *testing.T) {
	// CPF mascarado deve virar somente dígitos
	cpfCode := GeneratePixBRCode(BRCodeParams{
		PixKey:     "123.456.789-00",
		PixKeyType: "CPF",
		Name:       "Maria",
		Amount:     50,
	})
	if !strings.Contains(cpfCode, "011112345678900") {
		t.Errorf("esperado CPF sem máscara na subtag 01, obtido: %s", cpfCode)
	}

	// Telefone brasileiro mascarado deve virar +55DDNNNNNNNNN
	phoneCode := GeneratePixBRCode(BRCodeParams{
		PixKey:     "(11) 99999-8888",
		PixKeyType: "PHONE",
		Name:       "Maria",
		Amount:     50,
	})
	if !strings.Contains(phoneCode, "0114+5511999998888") {
		t.Errorf("esperado telefone em E.164 (+55) na subtag 01, obtido: %s", phoneCode)
	}

	// Chave acima de 77 bytes não deve corromper TLV (retorna vazio)
	tooLong := GeneratePixBRCode(BRCodeParams{
		PixKey:     strings.Repeat("a", 80),
		PixKeyType: "EMAIL",
		Name:       "Maria",
		Amount:     50,
	})
	if tooLong != "" {
		t.Errorf("esperado retorno vazio para chave Pix > 77 bytes, obtido: %s", tooLong)
	}
}
