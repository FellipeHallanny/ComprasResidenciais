package opencnpj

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
	defaultBaseURL = "https://api.opencnpj.org"
	defaultTimeout = 8 * time.Second
)

var (
	ErrInvalidCNPJ         = errors.New("cnpj inválido")
	ErrCNPJNotFound        = errors.New("cnpj não encontrado")
	ErrUpstreamUnavailable = errors.New("serviço OpenCNPJ indisponível")
)

type openCNPJPhone struct {
	DDD    string `json:"ddd"`
	Numero string `json:"numero"`
	IsFax  bool   `json:"is_fax"`
}

type openCNPJResponse struct {
	CNPJ                  string          `json:"cnpj"`
	RazaoSocial           string          `json:"razao_social"`
	NomeFantasia          string          `json:"nome_fantasia"`
	SituacaoCadastral     string          `json:"situacao_cadastral"`
	DataSituacaoCadastral string          `json:"data_situacao_cadastral"`
	MatrizFilial          string          `json:"matriz_filial"`
	TipoLogradouro        string          `json:"tipo_logradouro"`
	Logradouro            string          `json:"logradouro"`
	Numero                string          `json:"numero"`
	Complemento           string          `json:"complemento"`
	Bairro                string          `json:"bairro"`
	CEP                   string          `json:"cep"`
	UF                    string          `json:"uf"`
	Municipio             string          `json:"municipio"`
	Email                 string          `json:"email"`
	Telefones             []openCNPJPhone `json:"telefones"`
	CNAEPrincipal         string          `json:"cnae_principal"`
}

// Client implementa ports.CNPJService consumindo a API pública OpenCNPJ.
type Client struct {
	baseURL    string
	httpClient *http.Client
}

// Option permite customizar parâmetros do cliente HTTP da OpenCNPJ.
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

var _ ports.CNPJService = (*Client)(nil)

// Lookup valida e pesquisa os dados cadastrais do CNPJ via OpenCNPJ.
func (c *Client) Lookup(ctx context.Context, rawCNPJ string) (*domain.CNPJDetails, error) {
	clean := CleanCNPJ(rawCNPJ)
	if !ValidateCNPJ(clean) {
		return nil, fmt.Errorf("%w: CNPJ informado '%s' não possui formato ou dígitos verificadores válidos", ErrInvalidCNPJ, rawCNPJ)
	}

	reqURL := fmt.Sprintf("%s/%s", c.baseURL, clean)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, reqURL, nil)
	if err != nil {
		return nil, fmt.Errorf("falha ao criar requisição para OpenCNPJ: %w", err)
	}

	req.Header.Set("User-Agent", "ComprasResidenciais-App/1.0 (CNPJ Public Lookup)")
	req.Header.Set("Accept", "application/json")

	start := time.Now()
	resp, err := c.httpClient.Do(req)
	duration := time.Since(start)

	if err != nil {
		slog.WarnContext(ctx, "Falha na comunicação com a API OpenCNPJ",
			slog.String("cnpj", clean),
			slog.Duration("duration", duration),
			slog.Any("error", err),
		)
		return nil, fmt.Errorf("%w: %v", ErrUpstreamUnavailable, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("%w: %s", ErrCNPJNotFound, clean)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		slog.WarnContext(ctx, "Resposta não esperada da API OpenCNPJ",
			slog.Int("status", resp.StatusCode),
			slog.String("cnpj", clean),
			slog.String("response_sample", string(body)),
		)
		return nil, fmt.Errorf("%w: status HTTP %d retornado pelo provedor", ErrUpstreamUnavailable, resp.StatusCode)
	}

	var data openCNPJResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&data); err != nil {
		return nil, fmt.Errorf("falha ao decodificar JSON retornado pelo OpenCNPJ: %w", err)
	}

	// Formata telefone principal (se disponível, prioriza não-fax)
	primaryPhone := ""
	for _, ph := range data.Telefones {
		if !ph.IsFax && ph.DDD != "" && ph.Numero != "" {
			primaryPhone = formatPhone(ph.DDD, ph.Numero)
			break
		}
	}
	if primaryPhone == "" && len(data.Telefones) > 0 {
		ph := data.Telefones[0]
		if ph.DDD != "" && ph.Numero != "" {
			primaryPhone = formatPhone(ph.DDD, ph.Numero)
		}
	}

	formattedAddr := BuildFormattedAddress(
		data.TipoLogradouro,
		data.Logradouro,
		data.Numero,
		data.Complemento,
		data.Bairro,
		data.Municipio,
		data.UF,
		data.CEP,
	)

	details := &domain.CNPJDetails{
		CNPJ:                  clean,
		FormattedCNPJ:         FormatCNPJ(clean),
		RazaoSocial:           strings.TrimSpace(data.RazaoSocial),
		NomeFantasia:          strings.TrimSpace(data.NomeFantasia),
		SituacaoCadastral:     strings.TrimSpace(data.SituacaoCadastral),
		DataSituacaoCadastral: strings.TrimSpace(data.DataSituacaoCadastral),
		MatrizFilial:          strings.TrimSpace(data.MatrizFilial),
		TipoLogradouro:        strings.TrimSpace(data.TipoLogradouro),
		Logradouro:            strings.TrimSpace(data.Logradouro),
		Numero:                strings.TrimSpace(data.Numero),
		Complemento:           strings.TrimSpace(data.Complemento),
		Bairro:                strings.TrimSpace(data.Bairro),
		CEP:                   CleanCNPJ(data.CEP),
		FormattedCEP:          FormatCEP(data.CEP),
		UF:                    strings.ToUpper(strings.TrimSpace(data.UF)),
		Municipio:             strings.TrimSpace(data.Municipio),
		FormattedAddress:      formattedAddr,
		Telefone:              primaryPhone,
		Email:                 strings.ToLower(strings.TrimSpace(data.Email)),
		CNAEPrincipal:         strings.TrimSpace(data.CNAEPrincipal),
	}

	slog.InfoContext(ctx, "CNPJ consultado com sucesso via OpenCNPJ",
		slog.String("cnpj", clean),
		slog.String("razao_social", details.RazaoSocial),
		slog.String("nome_fantasia", details.NomeFantasia),
		slog.Duration("duration", duration),
	)

	return details, nil
}

func formatPhone(ddd, number string) string {
	d := strings.TrimSpace(ddd)
	n := strings.TrimSpace(number)
	if len(n) == 9 {
		return fmt.Sprintf("(%s) %s-%s", d, n[:5], n[5:])
	} else if len(n) == 8 {
		return fmt.Sprintf("(%s) %s-%s", d, n[:4], n[4:])
	}
	return fmt.Sprintf("(%s) %s", d, n)
}
