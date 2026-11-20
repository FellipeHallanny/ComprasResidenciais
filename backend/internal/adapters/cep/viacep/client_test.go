package viacep

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestValidateCEP(t *testing.T) {
	tests := []struct {
		name  string
		cep   string
		valid bool
	}{
		{"Valid formatted", "01001-000", true},
		{"Valid raw", "01001000", true},
		{"Too short", "1234567", false},
		{"Too long", "123456789", false},
		{"Letters only", "abcdefgh", false},
		{"Empty", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ValidateCEP(tt.cep)
			if got != tt.valid {
				t.Errorf("ValidateCEP(%q) = %v, want %v", tt.cep, got, tt.valid)
			}
		})
	}
}

func TestFormatCEP(t *testing.T) {
	raw := "01001000"
	expected := "01001-000"
	if got := FormatCEP(raw); got != expected {
		t.Errorf("FormatCEP(%q) = %q, want %q", raw, got, expected)
	}

	invalid := "123"
	if got := FormatCEP(invalid); got != invalid {
		t.Errorf("FormatCEP(%q) = %q, want %q", invalid, got, invalid)
	}
}

func TestBuildFormattedAddress(t *testing.T) {
	addr := BuildFormattedAddress("Praça da Sé", "lado ímpar", "Sé", "São Paulo", "SP", "01001000")
	expected := "Praça da Sé, lado ímpar, Sé, São Paulo - SP, CEP 01001-000"
	if addr != expected {
		t.Errorf("BuildFormattedAddress got %q, want %q", addr, expected)
	}
}

func TestClientLookup_Success(t *testing.T) {
	mockJSON := `{
		"cep": "01001-000",
		"logradouro": "Praça da Sé",
		"complemento": "lado ímpar",
		"bairro": "Sé",
		"localidade": "São Paulo",
		"uf": "SP",
		"ibge": "3550308",
		"ddd": "11"
	}`

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/01001000/json/" {
			t.Errorf("Unexpected path: %s", r.URL.Path)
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

	details, err := client.Lookup(context.Background(), "01001-000")
	if err != nil {
		t.Fatalf("Lookup returned error: %v", err)
	}

	if details.CEP != "01001000" {
		t.Errorf("CEP = %q, want 01001000", details.CEP)
	}
	if details.FormattedCEP != "01001-000" {
		t.Errorf("FormattedCEP = %q, want 01001-000", details.FormattedCEP)
	}
	if details.Logradouro != "Praça da Sé" {
		t.Errorf("Logradouro = %q, want Praça da Sé", details.Logradouro)
	}
	if details.Localidade != "São Paulo" {
		t.Errorf("Localidade = %q, want São Paulo", details.Localidade)
	}
	if details.UF != "SP" {
		t.Errorf("UF = %q, want SP", details.UF)
	}
	if details.FormattedAddress != "Praça da Sé, lado ímpar, Sé, São Paulo - SP, CEP 01001-000" {
		t.Errorf("FormattedAddress = %q", details.FormattedAddress)
	}
}

func TestClientLookup_NotFoundBooleanErro(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"erro": true}`))
	}))
	defer server.Close()

	client := NewClient(WithBaseURL(server.URL))

	_, err := client.Lookup(context.Background(), "99999-999")
	if !errors.Is(err, ErrCEPNotFound) {
		t.Fatalf("expected ErrCEPNotFound, got: %v", err)
	}
}

func TestClientLookup_NotFoundStringErro(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"erro": "true"}`))
	}))
	defer server.Close()

	client := NewClient(WithBaseURL(server.URL))

	_, err := client.Lookup(context.Background(), "99999-999")
	if !errors.Is(err, ErrCEPNotFound) {
		t.Fatalf("expected ErrCEPNotFound, got: %v", err)
	}
}

func TestClientLookup_InvalidCEP_NoNetwork(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewClient(WithBaseURL(server.URL))

	_, err := client.Lookup(context.Background(), "123")
	if !errors.Is(err, ErrInvalidCEP) {
		t.Fatalf("expected ErrInvalidCEP, got: %v", err)
	}
	if called {
		t.Errorf("Network call should not occur for invalid CEP")
	}
}
