package opencnpj

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestValidateCNPJ(t *testing.T) {
	tests := []struct {
		name  string
		cnpj  string
		valid bool
	}{
		{"Valid Assaí formatted", "06.057.223/0001-71", true},
		{"Valid Assaí raw", "06057223000171", true},
		{"Valid Petrobras", "33.000.167/0001-01", true},
		{"Valid Banco do Brasil", "00.000.000/0001-91", true},
		{"Invalid check digit", "06057223000170", false},
		{"Invalid second check digit", "06057223000172", false},
		{"All zeros", "00000000000000", false},
		{"All ones", "11111111111111", false},
		{"Too short", "123456789", false},
		{"Too long", "0605722300017199", false},
		{"Empty string", "", false},
		{"Letters only", "abcdefghijklmn", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateCNPJ(tt.cnpj)
			if got != tt.valid {
				t.Errorf("ValidateCNPJ(%q) = %v, want %v", tt.cnpj, got, tt.valid)
			}
		})
	}
}

func TestFormatCNPJ(t *testing.T) {
	raw := "06057223000171"
	expected := "06.057.223/0001-71"
	if got := FormatCNPJ(raw); got != expected {
		t.Errorf("FormatCNPJ(%q) = %q, want %q", raw, got, expected)
	}

	short := "12345"
	if got := FormatCNPJ(short); got != short {
		t.Errorf("FormatCNPJ(%q) = %q, want %q", short, got, short)
	}
}

func TestBuildFormattedAddress(t *testing.T) {
	addr := BuildFormattedAddress(
		"AVENIDA",
		"ARICANDUVA",
		"5555",
		"ANEXO ANCORA E",
		"VILA ARICANDUVA",
		"SAO PAULO",
		"SP",
		"03527904",
	)
	expected := "Avenida Aricanduva, 5555, ANEXO ANCORA E, Vila Aricanduva, Sao Paulo - SP, CEP 03527-904"
	if addr != expected {
		t.Errorf("BuildFormattedAddress got %q, want %q", addr, expected)
	}
}

func TestClientLookup_Success(t *testing.T) {
	mockJSON := `{
		"cnpj": "06057223000171",
		"razao_social": "SENDAS DISTRIBUIDORA S/A",
		"nome_fantasia": "ASSAI ATACADISTA",
		"situacao_cadastral": "Ativa",
		"data_situacao_cadastral": "2004-10-23",
		"matriz_filial": "Matriz",
		"tipo_logradouro": "AVENIDA",
		"logradouro": "ARICANDUVA",
		"numero": "5555",
		"complemento": "ANEXO ANCORA E",
		"bairro": "VILA ARICANDUVA",
		"cep": "03527904",
		"uf": "SP",
		"municipio": "SAO PAULO",
		"email": "PARALEGAL@ASSAI.COM.BR",
		"telefones": [{"ddd": "11", "numero": "34115000", "is_fax": false}],
		"cnae_principal": "4711302"
	}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/06057223000171" {
			t.Errorf("Unexpected path requested: %s", r.URL.Path)
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(mockJSON))
	}))
	defer server.Close()

	client := NewClient(
		WithBaseURL(server.URL),
		WithTimeout(2*time.Second),
	)

	details, err := client.Lookup(context.Background(), "06.057.223/0001-71")
	if err != nil {
		t.Fatalf("Lookup returned error: %v", err)
	}

	if details.CNPJ != "06057223000171" {
		t.Errorf("CNPJ = %q, want 06057223000171", details.CNPJ)
	}
	if details.FormattedCNPJ != "06.057.223/0001-71" {
		t.Errorf("FormattedCNPJ = %q, want 06.057.223/0001-71", details.FormattedCNPJ)
	}
	if details.RazaoSocial != "SENDAS DISTRIBUIDORA S/A" {
		t.Errorf("RazaoSocial = %q, want SENDAS DISTRIBUIDORA S/A", details.RazaoSocial)
	}
	if details.NomeFantasia != "ASSAI ATACADISTA" {
		t.Errorf("NomeFantasia = %q, want ASSAI ATACADISTA", details.NomeFantasia)
	}
	if details.Telefone != "(11) 3411-5000" {
		t.Errorf("Telefone = %q, want (11) 3411-5000", details.Telefone)
	}
	if details.DisplayName() != "ASSAI ATACADISTA" {
		t.Errorf("DisplayName = %q, want ASSAI ATACADISTA", details.DisplayName())
	}
}

func TestClientLookup_NotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":"not found"}`, http.StatusNotFound)
	}))
	defer server.Close()

	client := NewClient(WithBaseURL(server.URL))

	// Valid CNPJ format but not found on server
	_, err := client.Lookup(context.Background(), "06057223000171")
	if !errors.Is(err, ErrCNPJNotFound) {
		t.Fatalf("expected ErrCNPJNotFound, got: %v", err)
	}
}

func TestClientLookup_InvalidCNPJ_NoNetworkCall(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(WithBaseURL(server.URL))

	_, err := client.Lookup(context.Background(), "12345678901234")
	if !errors.Is(err, ErrInvalidCNPJ) {
		t.Fatalf("expected ErrInvalidCNPJ, got: %v", err)
	}
	if called {
		t.Errorf("Server should not have been called for invalid CNPJ")
	}
}
