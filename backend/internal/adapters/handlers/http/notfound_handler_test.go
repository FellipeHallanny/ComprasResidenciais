package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestNoRouteHandler(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("API path returns structured JSON with 404", func(t *testing.T) {
		router := gin.New()
		h := &HTTPHandler{}
		h.RegisterRoutes(router)

		req := httptest.NewRequest(http.MethodGet, "/api/v1/unknown-endpoint", nil)
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("esperado status 404, recebido %d", w.Code)
		}

		var body map[string]interface{}
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatalf("falha ao decodificar JSON de resposta: %v", err)
		}

		if body["error"] == nil {
			t.Errorf("campo 'error' ausente na resposta JSON")
		}
		if body["path"] != "/api/v1/unknown-endpoint" {
			t.Errorf("caminho incorreto na resposta: %v", body["path"])
		}
	})

	t.Run("Browser request returns styled 404 HTML", func(t *testing.T) {
		router := gin.New()
		h := &HTTPHandler{}
		h.RegisterRoutes(router)

		req := httptest.NewRequest(http.MethodGet, "/pagina-inexistente", nil)
		req.Header.Set("Accept", "text/html,application/xhtml+xml")
		w := httptest.NewRecorder()

		router.ServeHTTP(w, req)

		if w.Code != http.StatusNotFound {
			t.Fatalf("esperado status 404, recebido %d", w.Code)
		}

		contentType := w.Header().Get("Content-Type")
		if !strings.Contains(contentType, "text/html") {
			t.Errorf("Content-Type esperado text/html, recebido %s", contentType)
		}

		bodyStr := w.Body.String()
		if !strings.Contains(bodyStr, "Corredor Não Encontrado") {
			t.Errorf("HTML não contém a mensagem 'Corredor Não Encontrado'")
		}
		if !strings.Contains(bodyStr, "/pagina-inexistente") {
			t.Errorf("HTML não contém o caminho requisitado")
		}
	})
}
