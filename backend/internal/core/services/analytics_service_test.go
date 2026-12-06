package services_test

import (
	"context"
	"testing"

	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/ports"
	"ComprasResidenciais/internal/core/services"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

type mockAnalyticsProductRepo struct {
	ports.CanonicalProductRepository
	textResults     []domain.CanonicalProduct
	semanticResults []domain.CanonicalProduct
	lastMinSim      float32
	semanticCalls   int
}

func (m *mockAnalyticsProductRepo) ListAll(ctx context.Context) ([]domain.CanonicalProduct, error) {
	return m.textResults, nil
}

func (m *mockAnalyticsProductRepo) SearchByName(ctx context.Context, query string) ([]domain.CanonicalProduct, error) {
	return m.textResults, nil
}

func (m *mockAnalyticsProductRepo) SearchSemantic(ctx context.Context, vec pgvector.Vector, minSimilarity float32, limit int) ([]domain.CanonicalProduct, error) {
	m.semanticCalls++
	m.lastMinSim = minSimilarity
	return m.semanticResults, nil
}

type countingEmbedder struct {
	vec   pgvector.Vector
	calls int
}

func (c *countingEmbedder) GenerateEmbedding(ctx context.Context, text string) (pgvector.Vector, error) {
	c.calls++
	return c.vec, nil
}

func TestAnalyticsService_SearchProducts_TextHitSkipsEmbedder(t *testing.T) {
	beerCoronaID := uuid.New()
	beerPrayaID := uuid.New()

	repo := &mockAnalyticsProductRepo{
		textResults: []domain.CanonicalProduct{
			{ID: beerCoronaID, Name: "CERVEJA CORONA", BaseUnit: "un"},
			{ID: beerPrayaID, Name: "CERVEJA PRAYA LAGER", BaseUnit: "un"},
		},
		semanticResults: []domain.CanonicalProduct{
			{ID: uuid.New(), Name: "HEINEKEN LONG NECK", BaseUnit: "un"},
		},
	}
	embedder := &countingEmbedder{vec: pgvector.NewVector([]float32{0.3, 0.4})}

	svc := services.NewAnalyticsService(nil, repo, embedder)
	got, err := svc.SearchProducts(context.Background(), "Cerveja")
	if err != nil {
		t.Fatalf("SearchProducts falhou: %v", err)
	}
	if embedder.calls != 0 || repo.semanticCalls != 0 {
		t.Errorf("busca com match textual não deveria chamar Gemini/SearchSemantic (embedder=%d, semantic=%d)", embedder.calls, repo.semanticCalls)
	}
	if len(got) != 2 || got[0].ID != beerCoronaID || got[1].ID != beerPrayaID {
		t.Fatalf("esperava os 2 resultados textuais, obteve %+v", got)
	}
}

func TestAnalyticsService_SearchProducts_FallsBackToSemanticWhenTextEmpty(t *testing.T) {
	beerCoronaID := uuid.New()
	repo := &mockAnalyticsProductRepo{
		semanticResults: []domain.CanonicalProduct{
			{ID: beerCoronaID, Name: "CERVEJA CORONA", BaseUnit: "un"},
		},
	}
	embedder := &countingEmbedder{vec: pgvector.NewVector([]float32{0.3, 0.4})}

	svc := services.NewAnalyticsService(nil, repo, embedder)
	got, err := svc.SearchProducts(context.Background(), "bebida alcoolica")
	if err != nil {
		t.Fatalf("SearchProducts falhou: %v", err)
	}
	if embedder.calls != 1 || repo.semanticCalls != 1 {
		t.Errorf("esperava 1 chamada ao fallback semântico, obteve embedder=%d semantic=%d", embedder.calls, repo.semanticCalls)
	}
	if repo.lastMinSim < 0.65 {
		t.Errorf("esperava corte mínimo de similaridade na busca semântica >= 0.65, obteve %.2f", repo.lastMinSim)
	}
	if len(got) != 1 || got[0].ID != beerCoronaID {
		t.Fatalf("esperava CERVEJA CORONA no fallback semântico, obteve %+v", got)
	}
}

func TestAnalyticsService_SearchProducts_EmptyWhenNothingMatches(t *testing.T) {
	repo := &mockAnalyticsProductRepo{}
	embedder := &countingEmbedder{vec: pgvector.NewVector([]float32{0.3, 0.4})}

	svc := services.NewAnalyticsService(nil, repo, embedder)
	got, err := svc.SearchProducts(context.Background(), "ProdutoInexistenteXYZ")
	if err != nil {
		t.Fatalf("SearchProducts falhou: %v", err)
	}
	if got == nil || len(got) != 0 {
		t.Fatalf("esperava slice vazio não-nulo para busca sem correspondência, obteve %#v", got)
	}
}
