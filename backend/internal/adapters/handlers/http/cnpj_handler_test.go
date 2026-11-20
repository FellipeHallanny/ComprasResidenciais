package http

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"ComprasResidenciais/internal/adapters/cnpj/opencnpj"
	"ComprasResidenciais/internal/core/domain"

	"github.com/gin-gonic/gin"
)

type mockCNPJService struct {
	lookupFunc func(ctx context.Context, cnpj string) (*domain.CNPJDetails, error)
}

func (m *mockCNPJService) Lookup(ctx context.Context, cnpj string) (*domain.CNPJDetails, error) {
	if m.lookupFunc != nil {
		return m.lookupFunc(ctx, cnpj)
	}
	return nil, errors.New("lookup not implemented")
}

func setupTestRouter(svc *mockCNPJService) *gin.Engine {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	handler := &HTTPHandler{
		cnpjService: svc,
	}
	r.GET("/api/v1/cnpj/:cnpj", handler.lookupCNPJ)
	return r
}

func TestLookupCNPJ_Success(t *testing.T) {
	mockSvc := &mockCNPJService{
		lookupFunc: func(ctx context.Context, cnpj string) (*domain.CNPJDetails, error) {
			return &domain.CNPJDetails{
				CNPJ:             "06057223000171",
				FormattedCNPJ:    "06.057.223/0001-71",
				RazaoSocial:      "SENDAS DISTRIBUIDORA S/A",
				NomeFantasia:     "ASSAI ATACADISTA",
				FormattedAddress: "Avenida Aricanduva, 5555, Vila Aricanduva, Sao Paulo - SP, CEP 03527-904",
			}, nil
		},
	}

	router := setupTestRouter(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cnpj/06057223000171", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("expected status 200 OK, got %d: %s", w.Code, w.Body.String())
	}

	var res domain.CNPJDetails
	if err := json.Unmarshal(w.Body.Bytes(), &res); err != nil {
		t.Fatalf("failed to decode response: %v", err)
	}

	if res.RazaoSocial != "SENDAS DISTRIBUIDORA S/A" {
		t.Errorf("expected RazaoSocial 'SENDAS DISTRIBUIDORA S/A', got %q", res.RazaoSocial)
	}
	if res.NomeFantasia != "ASSAI ATACADISTA" {
		t.Errorf("expected NomeFantasia 'ASSAI ATACADISTA', got %q", res.NomeFantasia)
	}
}

func TestLookupCNPJ_InvalidFormat(t *testing.T) {
	mockSvc := &mockCNPJService{
		lookupFunc: func(ctx context.Context, cnpj string) (*domain.CNPJDetails, error) {
			return nil, opencnpj.ErrInvalidCNPJ
		},
	}

	router := setupTestRouter(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cnpj/11111111111111", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Fatalf("expected status 400 Bad Request, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLookupCNPJ_NotFound(t *testing.T) {
	mockSvc := &mockCNPJService{
		lookupFunc: func(ctx context.Context, cnpj string) (*domain.CNPJDetails, error) {
			return nil, opencnpj.ErrCNPJNotFound
		},
	}

	router := setupTestRouter(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cnpj/06057223000171", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusNotFound {
		t.Fatalf("expected status 404 Not Found, got %d: %s", w.Code, w.Body.String())
	}
}

func TestLookupCNPJ_UpstreamFailure(t *testing.T) {
	mockSvc := &mockCNPJService{
		lookupFunc: func(ctx context.Context, cnpj string) (*domain.CNPJDetails, error) {
			return nil, opencnpj.ErrUpstreamUnavailable
		},
	}

	router := setupTestRouter(mockSvc)

	req, _ := http.NewRequest(http.MethodGet, "/api/v1/cnpj/06057223000171", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadGateway {
		t.Fatalf("expected status 502 Bad Gateway, got %d: %s", w.Code, w.Body.String())
	}
}
