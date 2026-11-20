package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"ComprasResidenciais/internal/adapters/cep/viacep"
	"ComprasResidenciais/internal/core/domain"

	"github.com/gin-gonic/gin"
)

type mockCEPService struct {
	lookupFunc func(ctx context.Context, cep string) (*domain.CEPDetails, error)
}

func (m *mockCEPService) Lookup(ctx context.Context, cep string) (*domain.CEPDetails, error) {
	if m.lookupFunc != nil {
		return m.lookupFunc(ctx, cep)
	}
	return nil, errors.New("lookup not implemented")
}

func setupTestRouterCEP(svc *mockCEPService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	handler := &HTTPHandler{
		cepService: svc,
	}
	r.GET("/api/v1/cep/:cep", handler.lookupCEP)
	return r
}

func TestLookupCEP_Success(t *testing.T) {
	mockSvc := &mockCEPService{
		lookupFunc: func(ctx context.Context, cep string) (*domain.CEPDetails, error) {
			return &domain.CEPDetails{
				CEP:              "01001000",
				FormattedCEP:     "01001-000",
				Logradouro:       "Praça da Sé",
				Complemento:      "lado ímpar",
				Bairro:           "Sé",
				Localidade:       "São Paulo",
				UF:               "SP",
				FormattedAddress: "Praça da Sé, lado ímpar, Sé, São Paulo - SP, CEP 01001-000",
			}, nil
		},
	}

	router := setupTestRouterCEP(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cep/01001-000", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	var res domain.CEPDetails
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if res.Logradouro != "Praça da Sé" {
		t.Errorf("expected Logradouro 'Praça da Sé', got %q", res.Logradouro)
	}
	if res.Localidade != "São Paulo" {
		t.Errorf("expected Localidade 'São Paulo', got %q", res.Localidade)
	}
	if res.UF != "SP" {
		t.Errorf("expected UF 'SP', got %q", res.UF)
	}
}

func TestLookupCEP_InvalidFormat(t *testing.T) {
	mockSvc := &mockCEPService{
		lookupFunc: func(ctx context.Context, cep string) (*domain.CEPDetails, error) {
			return nil, viacep.ErrInvalidCEP
		},
	}

	router := setupTestRouterCEP(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cep/123", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 Bad Request, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLookupCEP_NotFound(t *testing.T) {
	mockSvc := &mockCEPService{
		lookupFunc: func(ctx context.Context, cep string) (*domain.CEPDetails, error) {
			return nil, viacep.ErrCEPNotFound
		},
	}

	router := setupTestRouterCEP(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cep/99999999", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404 Not Found, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLookupCEP_UpstreamFailure(t *testing.T) {
	mockSvc := &mockCEPService{
		lookupFunc: func(ctx context.Context, cep string) (*domain.CEPDetails, error) {
			return nil, viacep.ErrUpstreamUnavailable
		},
	}

	router := setupTestRouterCEP(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cep/01001000", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected status 502 Bad Gateway, got %d: %s", w.Code, w.Body.String())
	}
}
