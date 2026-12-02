package gemini

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"

	"github.com/google/generative-ai-go/genai"
	"github.com/pgvector/pgvector-go"
	"google.golang.org/api/option"
)

type GeminiAdapter struct {
	client     *genai.Client
	apiKey     string
	httpClient *http.Client
	modelName  string
}

type geminiEmbedPart struct {
	Text string `json:"text"`
}

type geminiEmbedContent struct {
	Parts []geminiEmbedPart `json:"parts"`
}

type geminiEmbedRequest struct {
	Content              geminiEmbedContent `json:"content"`
	TaskType             string             `json:"taskType,omitempty"`
	OutputDimensionality int                `json:"outputDimensionality"`
}

func normalizeReceiptMIME(mimeType string) (string, error) {
	mimeType = strings.ToLower(strings.TrimSpace(mimeType))
	if mimeType == "" {
		return "image/jpeg", nil
	}

	switch mimeType {
	case "application/pdf",
		"image/jpeg",
		"image/png",
		"image/webp",
		"image/heic",
		"image/heif":
		return mimeType, nil
	default:
		return "", fmt.Errorf("unsupported receipt MIME type: %s", mimeType)
	}
}

// NewGeminiAdapter inicializa o cliente Gemini usando a chave de API fornecida
// OTIMIZAÇÃO: Transporte HTTP customizado com MaxIdleConnsPerHost: 25 e keep-alive para
// eliminar TLS Handshake repetidos nas chamadas à API do Gemini.
func NewGeminiAdapter(ctx context.Context, apiKey string, modelName ...string) (*GeminiAdapter, error) {
	if apiKey == "" {
		return nil, errors.New("GEMINI_API_KEY is required for Gemini adapter")
	}

	selectedModel := "gemini-3.5-flash-lite"
	if len(modelName) > 0 && strings.TrimSpace(modelName[0]) != "" {
		selectedModel = strings.TrimSpace(modelName[0])
	} else if envModel := strings.TrimSpace(os.Getenv("GEMINI_MODEL")); envModel != "" {
		selectedModel = envModel
	}

	client, err := genai.NewClient(ctx, option.WithAPIKey(apiKey))
	if err != nil {
		return nil, fmt.Errorf("failed to create Gemini client: %w", err)
	}

	customTransport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   25,
		MaxConnsPerHost:       50,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		ResponseHeaderTimeout: 15 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	return &GeminiAdapter{
		client: client,
		apiKey: apiKey,
		httpClient: &http.Client{
			Timeout:   30 * time.Second,
			Transport: customTransport,
		},
		modelName: selectedModel,
	}, nil
}

// generateWithFallback tenta gerar conteúdo com o modelo configurado e faz fallback automático
// caso ocorra 503 (alta demanda transitória), 404 (depreciação de versão) ou rate limit.
func (a *GeminiAdapter) generateWithFallback(ctx context.Context, parts ...genai.Part) (*genai.GenerateContentResponse, error) {
	candidateModels := make([]string, 0, 5)
	if a.modelName != "" {
		candidateModels = append(candidateModels, a.modelName)
	}
	fallbacks := []string{"gemini-3.5-flash-lite", "gemini-3-flash-preview", "gemini-3.8-flash", "gemini-3.1-flash-lite"}
	for _, fb := range fallbacks {
		found := false
		for _, m := range candidateModels {
			if m == fb {
				found = true
				break
			}
		}
		if !found {
			candidateModels = append(candidateModels, fb)
		}
	}

	var lastErr error
	for _, mName := range candidateModels {
		model := a.client.GenerativeModel(mName)
		model.SetTemperature(0.1)
		model.ResponseMIMEType = "application/json"

		resp, err := model.GenerateContent(ctx, parts...)
		if err == nil {
			return resp, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, fmt.Errorf("gemini generative models failed (last error: %w)", lastErr)
}

// GenerateEmbedding gera vetor de 768 dimensões com gemini-embedding-001
// OTIMIZAÇÃO: Payload com tipagem estática sem boxing em interface{} e streaming com
// json.NewDecoder para zero buffers intermediários na memória.
func (a *GeminiAdapter) GenerateEmbedding(ctx context.Context, text string) (pgvector.Vector, error) {
	url := "https://generativelanguage.googleapis.com/v1beta/models/gemini-embedding-001:embedContent"

	reqBody := geminiEmbedRequest{
		Content: geminiEmbedContent{
			Parts: []geminiEmbedPart{{Text: text}},
		},
		TaskType:             "SEMANTIC_SIMILARITY",
		OutputDimensionality: 768,
	}

	payload, err := json.Marshal(reqBody)
	if err != nil {
		return pgvector.Vector{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewBuffer(payload))
	if err != nil {
		return pgvector.Vector{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-goog-api-key", a.apiKey)

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return pgvector.Vector{}, fmt.Errorf("failed to call gemini embedding API: %w", err)
	}
	defer func() {
		// Drena o restante do body para permitir reuso de conexão TCP no pool Keep-Alive
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
	}()

	if resp.StatusCode != http.StatusOK {
		errBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 1024))
		return pgvector.Vector{}, fmt.Errorf("gemini embedding API returned status %d: %s", resp.StatusCode, string(errBytes))
	}

	var res struct {
		Embedding struct {
			Values []float32 `json:"values"`
		} `json:"embedding"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return pgvector.Vector{}, fmt.Errorf("failed to decode gemini embedding response: %w", err)
	}

	if len(res.Embedding.Values) == 0 {
		return pgvector.Vector{}, errors.New("empty embedding values returned from Gemini")
	}

	return pgvector.NewVector(res.Embedding.Values), nil
}

// ParseReceipt envia a imagem ou PDF do cupom fiscal para o Gemini extrair os dados estruturados
func (a *GeminiAdapter) ParseReceipt(ctx context.Context, fileBytes []byte, mimeType string) (*ports.ParsedReceipt, error) {
	now := time.Now()
	prompt := fmt.Sprintf(`
Você é um especialista em extração de dados fiscais de cupons e notas fiscais de supermercado brasileiras (NFC-e / Cupom SAT).
Data atual de referência: %s.
Analise a imagem/documento e extraia rigorosamente as informações no formato JSON com a seguinte estrutura:

{
  "store_name": "Nome Fantasia ou Razão Social do Mercado",
  "store_cnpj": "00.000.000/0000-00",
  "purchased_at": "Data/hora ISO 8601 da nota ou string vazia se ilegível",
  "total_amount": 150.40,
  "fiscal_key": "44 dígitos se visível, senão vazio",
  "items": [
    {
      "raw_description": "Descrição exata do item na nota",
      "canonical_name": "Nome limpo e legível do produto expandindo abreviações de cupom, sem códigos, quantidades ou peso/volume (ex: Arroz Tio João, Leite Integral Piracanjuba)",
      "quantity": 1.0,
      "package_size": 5.0,
      "package_unit": "kg",
      "total_price": 23.95
    }
  ]
}

Regras:
1. Para cada item, identifique o tamanho da embalagem e unidade:
- Se comprou "ARROZ TIO JOAO 5KG", package_size: 5.0, package_unit: "kg", quantity: 1.0, canonical_name: "Arroz Tio João".
- Se comprou "5 pct de ARROZ 1KG", package_size: 1.0, package_unit: "kg", quantity: 5.0, canonical_name: "Arroz".
- Unidades permitidas para package_unit: "kg", "g", "L", "ml", "un".
2. Em "canonical_name", expanda abreviações típicas de cupom fiscal brasileiro (ex: "ARR" -> "Arroz", "INT" -> "Integral", "DET LIQ" -> "Detergente Líquido", "ACUC" -> "Açúcar") e remova pesos, volumes, códigos numéricos e "UN/PCT/CX".
3. Se a data de emissão não estiver legível ou visível na nota, retorne string vazia "".
`, now.Format("02/01/2006"))

	mimeType, err := normalizeReceiptMIME(mimeType)
	if err != nil {
		return nil, err
	}

	partData := genai.Blob{
		MIMEType: mimeType,
		Data:     fileBytes,
	}
	resp, err := a.generateWithFallback(ctx, partData, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("gemini vision error: %w", err)
	}

	if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil || len(resp.Candidates[0].Content.Parts) == 0 {
		return nil, errors.New("no response generated from gemini")
	}

	var sb strings.Builder
	sb.Grow(4096)
	for _, part := range resp.Candidates[0].Content.Parts {
		if txt, ok := part.(genai.Text); ok {
			sb.WriteString(string(txt))
		}
	}

	cleaned := strings.TrimSpace(sb.String())
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var rawReceipt struct {
		StoreName   string                    `json:"store_name"`
		StoreCNPJ   string                    `json:"store_cnpj"`
		PurchasedAt string                    `json:"purchased_at"`
		TotalAmount float64                   `json:"total_amount"`
		FiscalKey   string                    `json:"fiscal_key"`
		Items       []ports.ParsedReceiptItem `json:"items"`
	}

	if err := json.Unmarshal([]byte(cleaned), &rawReceipt); err != nil {
		return nil, fmt.Errorf("failed to unmarshal gemini response to JSON: %w (raw: %s)", err, cleaned)
	}

	receiptDate := now
	if strings.TrimSpace(rawReceipt.PurchasedAt) != "" {
		for _, layout := range []string{
			time.RFC3339,
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
			"2006-01-02",
			"02/01/2006 15:04:05",
			"02/01/2006",
		} {
			if t, err := time.Parse(layout, strings.TrimSpace(rawReceipt.PurchasedAt)); err == nil {
				receiptDate = t
				break
			}
		}
	}

	parsed := ports.ParsedReceipt{
		StoreName:   rawReceipt.StoreName,
		StoreCNPJ:   rawReceipt.StoreCNPJ,
		PurchasedAt: receiptDate,
		TotalAmount: rawReceipt.TotalAmount,
		FiscalKey:   rawReceipt.FiscalKey,
		Items:       rawReceipt.Items,
	}

	return &parsed, nil
}

// ParseAudioIntent analisa mensagem de voz em áudio (.ogg, .mp3, etc) e extrai intenção de compras ou lista
func (a *GeminiAdapter) ParseAudioIntent(ctx context.Context, audioBytes []byte, mimeType string) (*domain.ParsedAudioIntent, error) {
	if mimeType == "" {
		mimeType = "audio/ogg"
	}

	currentRefTime := time.Now()
	prompt := fmt.Sprintf(`
Você é o assistente inteligente do Pechincha, focado em gestão, economia e compras domésticas no Brasil.
Data e hora atual de referência: %s (ano de %d).
Ouça o áudio com atenção e extraia as intenções e itens no formato JSON com a seguinte estrutura:

{
  "intent": "PURCHASE | SHOPPING_LIST | UNKNOWN",
  "store_name": "Nome do local se mencionado (ex: Feira da Vila, Sacolão, Padaria, Açougue)",
  "date_mentioned": false,
  "purchased_at": "",
  "total_amount": 0.0,
  "items": [
    {
      "raw_description": "Nome do produto",
      "quantity": 1.0,
      "package_size": 1.0,
      "package_unit": "kg",
      "total_price": 10.0
    }
  ],
  "shopping_list_items": [
    "Item 1 para comprar",
    "Item 2 para comprar"
  ],
  "transcript": "Transcrição fiel do áudio em português",
  "clarification_note": "Aviso se faltou informação relevante (ex: preço ou quantidade não compreendidos)"
}

Regras:
1. Regras cruciais para data (date_mentioned e purchased_at):
   - date_mentioned DEVE ser true APENAS se o usuário disse explicitamente no áudio QUANDO realizou a compra (exemplos: "ontem", "anteontem", "semana passada", "quarta-feira", "dia 10").
   - Se o usuário NÃO disse data ou hora no áudio, defina OBRIGATORIAMENTE date_mentioned = false e purchased_at = "". NUNCA presuma ou invente uma data!
   - Se date_mentioned for true, calcule a data relativa à data de referência fornecida (%s) e retorne no formato ISO 8601 (YYYY-MM-DDTHH:MM:SSZ).
2. Se o áudio descreve compras já realizadas (ex: "comprei 2 quilos de carne por 50 reais no Telefrango"), defina intent = "PURCHASE".
   - Extraia os produtos para "items".
   - Se disse "duas dúzias", quantity=2, package_unit="un", package_size=12.
   - Se disse "um quilo e meio", quantity=1.5, package_unit="kg", package_size=1.0.
   - Unidades permitidas para package_unit: "kg", "g", "L", "ml", "un".
   - Calcule ou extraia total_amount e total_price de cada item. Se o usuário mencionou o total global e não dividiu pelos itens, distribua proporcionalmente ou coloque o total_price estimado e anote em clarification_note.
3. Se o áudio é um pedido de adição à lista de compras ou lembrete de compras futuras (ex: "precisamos comprar leite e sabão", "adiciona café na lista"), defina intent = "SHOPPING_LIST" e liste os itens em "shopping_list_items".
4. Se não tiver relação com compras ou o áudio for inaudível/vazio, intent = "UNKNOWN".
`, currentRefTime.Format(time.RFC3339), currentRefTime.Year(), currentRefTime.Format("02/01/2006 15:04"))

	partData := genai.Blob{
		MIMEType: mimeType,
		Data:     audioBytes,
	}
	resp, err := a.generateWithFallback(ctx, partData, genai.Text(prompt))
	if err != nil {
		return nil, fmt.Errorf("gemini audio error: %w", err)
	}

	if len(resp.Candidates) == 0 || resp.Candidates[0].Content == nil || len(resp.Candidates[0].Content.Parts) == 0 {
		return nil, errors.New("no response generated from gemini for audio")
	}

	var sb strings.Builder
	sb.Grow(4096)
	for _, part := range resp.Candidates[0].Content.Parts {
		if txt, ok := part.(genai.Text); ok {
			sb.WriteString(string(txt))
		}
	}

	cleaned := strings.TrimSpace(sb.String())
	cleaned = strings.TrimPrefix(cleaned, "```json")
	cleaned = strings.TrimPrefix(cleaned, "```")
	cleaned = strings.TrimSuffix(cleaned, "```")
	cleaned = strings.TrimSpace(cleaned)

	var rawIntent struct {
		Intent            domain.AudioIntentType   `json:"intent"`
		StoreName         string                   `json:"store_name"`
		DateMentioned     bool                     `json:"date_mentioned"`
		PurchasedAt       string                   `json:"purchased_at"`
		TotalAmount       float64                  `json:"total_amount"`
		Items             []domain.ParsedAudioItem `json:"items"`
		ShoppingListItems []string                 `json:"shopping_list_items"`
		Transcript        string                   `json:"transcript"`
		ClarificationNote string                   `json:"clarification_note"`
	}

	if err := json.Unmarshal([]byte(cleaned), &rawIntent); err != nil {
		return nil, fmt.Errorf("failed to parse audio json: %w (raw: %s)", err, cleaned)
	}

	purchaseDate := currentRefTime
	if rawIntent.DateMentioned && strings.TrimSpace(rawIntent.PurchasedAt) != "" {
		for _, layout := range []string{
			time.RFC3339,
			"2006-01-02T15:04:05",
			"2006-01-02 15:04:05",
			"2006-01-02",
			"02/01/2006 15:04:05",
			"02/01/2006",
		} {
			if t, err := time.Parse(layout, strings.TrimSpace(rawIntent.PurchasedAt)); err == nil {
				purchaseDate = t
				break
			}
		}
	}

	parsed := domain.ParsedAudioIntent{
		Intent:            rawIntent.Intent,
		StoreName:         rawIntent.StoreName,
		DateMentioned:     rawIntent.DateMentioned,
		PurchasedAt:       purchaseDate,
		TotalAmount:       rawIntent.TotalAmount,
		Items:             rawIntent.Items,
		ShoppingListItems: rawIntent.ShoppingListItems,
		Transcript:        rawIntent.Transcript,
		ClarificationNote: rawIntent.ClarificationNote,
	}

	return &parsed, nil
}
