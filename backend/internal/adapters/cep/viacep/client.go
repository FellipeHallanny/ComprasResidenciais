package viacep

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"
)

const (
	defaultBaseURL = "https://viacep.com.br/ws"
	defaultTimeout = 6 * time.Second
)

var (
	ErrInvalidCEP          = errors.New("cep inválido")
	ErrCEPNotFound         = errors.New("cep não encontrado")
	ErrUpstreamUnavailable = errors.New("serviço ViaCEP indisponível")
)

type viaCEPResponse struct {
	CEP         string `json:"cep"`
	Logradouro  string `json:"logradouro"`
	Complemento string `json:"complemento"`
	Bairro      string `json:"bairro"`
	Localidade  string `json:"localidade"`
	UF          string `json:"uf"`
	Estado      string `json:"estado"`
	Regiao      string `json:"regiao"`
	IBGE        string `json:"ibge"`
	DDD         string `json:"ddd"`
	Erro        any    `json:"erro"`
}

func isViaCEPErro(val any) bool {
	if val == nil {
		return false
	}
	switch v := val.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(v, "true")
	default:
		return false
	}
}

// Client implementa ports.CEPService consumindo a API pública do ViaCEP.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// Option permite customizar parâmetros do cliente HTTP do ViaCEP.
type Option func(*Client)

// WithBaseURL define a URL base do serviço (útil para testes unitários com httptest).
func WithBaseURL(url string) Option {
	return func(c *Client) {
		c.baseURL = strings.TrimRight(url, "/")
	}
}

// WithHTTPClient injeta uma instância personalizada de http.Client.
func WithHTTPClient(client *http.Client) Option {
	return func(c *Client) {
		c.httpClient = client
	}
}

// WithTimeout configura o tempo limite de requisição.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		c.httpClient.Timeout = d
	}
}

// NewClient cria uma nova instância de Client pronta para produção.
func NewClient(opts ...Option) *Client {
	c := &Client{
		baseURL: defaultBaseURL,
		httpClient: &http.Client{
			Timeout: defaultTimeout,
			Transport: &http.Transport{
				MaxIdleConns:        50,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     60 * time.Second,
			},
		},
	}

	for _, opt := range opts {
		opt(c)
	}

	return c
}

var _ ports.CEPService = (*Client)(nil)

// Lookup valida e pesquisa os dados cadastrais do CEP via ViaCEP.
func (c *Client) Lookup(ctx context.Context, rawCEP string) (*domain.CEPDetails, error) {
	clean := CleanCEP(rawCEP)
	if !ValidateCEP(clean) {
		return nil, fmt.Errorf("%w: CEP '%s' deve conter exatamente 8 dígitos numéricos", ErrInvalidCEP, rawCEP)
	}

	reqURL := fmt.Sprintf("%s/%s/json/", c.baseURL, clean)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("falha ao criar requisição para ViaCEP: %w", err)
	}

	req.Header.Set("User-Agent", "ComprasResidenciais-App/1.0 (CEP Public Lookup)")
	req.Header.Set("Accept", "application/json")

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	duration := time.Since(start)

	if err != nil {
		slog.WarnContext(ctx, "Falha na comunicação com a API ViaCEP",
			slog.String("cep", clean),
			slog.Duration("duration", duration),
			slog.Any("error", err),
		)
		return nil, fmt.Errorf("%w: %v", ErrUpstreamUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusBadRequest {
		return nil, fmt.Errorf("%w: %s", ErrCEPNotFound, clean)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		slog.WarnContext(ctx, "Resposta não esperada da API ViaCEP",
			slog.Int("status", resp.StatusCode),
			slog.String("cep", clean),
			slog.String("response_sample", string(body)),
		)
		return nil, fmt.Errorf("%w: status HTTP %d retornado pelo provedor", ErrUpstreamUnavailable, resp.StatusCode)
	}

	var data viaCEPResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&data); err != nil {
		return nil, fmt.Errorf("falha ao decodificar JSON retornado pelo ViaCEP: %w", err)
	}

	if isViaCEPErro(data.Erro) {
		return nil, fmt.Errorf("%w: %s não encontrado na base dos Correios", ErrCEPNotFound, clean)
	}

	formattedAddr := BuildFormattedAddress(
		data.Logradouro,
		data.Complemento,
		data.Bairro,
		data.Localidade,
		data.UF,
		clean,
	)

	details := &domain.CEPDetails{
		CEP:              clean,
		FormattedCEP:     FormatCEP(clean),
		Logradouro:       strings.TrimSpace(data.Logradouro),
		Complemento:      strings.TrimSpace(data.Complemento),
		Bairro:           strings.TrimSpace(data.Bairro),
		Localidade:       strings.TrimSpace(data.Localidade),
		UF:               strings.ToUpper(strings.TrimSpace(data.UF)),
		Estado:           strings.TrimSpace(data.Estado),
		Regiao:           strings.TrimSpace(data.Regiao),
		IBGE:             strings.TrimSpace(data.IBGE),
		DDD:              strings.TrimSpace(data.DDD),
		FormattedAddress: formattedAddr,
	}

	slog.InfoContext(ctx, "CEP consultado com sucesso via ViaCEP",
		slog.String("cep", clean),
		slog.String("logradouro", details.Logradouro),
		slog.String("localidade", details.Localidade),
		slog.String("uf", details.UF),
		slog.Duration("duration", duration),
	)

	return details, nil
}
