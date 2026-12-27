package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	pgRepo "ComprasResidenciais/internal/adapters/repositories/postgres"
	"ComprasResidenciais/internal/core/domain"
	"ComprasResidenciais/internal/core/services"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvec "github.com/pgvector/pgvector-go/pgx"
	"golang.org/x/crypto/bcrypt"
)

// twoHouseholds é a API inteira sobre um banco próprio, com a casa legada (A) e uma segunda casa (B).
// Os testes de isolamento de cada recurso partem daqui.
type twoHouseholds struct {
	t      *testing.T
	pool   *pgxpool.Pool
	router *gin.Engine
	a, b   household
}

type household struct {
	id            uuid.UUID
	admin, member *domain.User
	adminToken    string
}

// Roda só com TEST_DATABASE_URL apontando para um Postgres descartável (pgvector/pgvector:pg16).
// Cria um banco por teste para não disputar as migrações com os testes do pacote postgres.
func newTwoHouseholds(t *testing.T) *twoHouseholds {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL não definido")
	}
	ctx := context.Background()

	server, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	name := "it_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	if _, err := server.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = server.Exec(ctx, "DROP DATABASE "+name+" WITH (FORCE)")
		server.Close()
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ConnConfig.Database = name
	cfg.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		if _, err := conn.Exec(ctx, `CREATE EXTENSION IF NOT EXISTS vector`); err != nil {
			return err
		}
		return pgxvec.RegisterTypes(ctx, conn)
	}
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := pgRepo.RunAutoMigrations(ctx, pool); err != nil {
		t.Fatal(err)
	}

	users := pgRepo.NewUserRepository(pool)
	auth := services.NewAuthService(users, "segredo-de-teste")

	gin.SetMode(gin.TestMode)
	h := &HTTPHandler{authService: auth, userService: services.NewUserService(users)}
	router := gin.New()
	h.RegisterRoutes(router)
	t.Cleanup(h.Close)

	f := &twoHouseholds{t: t, pool: pool, router: router}
	hash, err := bcrypt.GenerateFromPassword([]byte("senha123"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	newHousehold := func(id uuid.UUID, label string) household {
		if _, err := pool.Exec(ctx, `INSERT INTO households (id, name) VALUES ($1, $2) ON CONFLICT (id) DO NOTHING`, id, label); err != nil {
			t.Fatal(err)
		}
		newUser := func(kind, role, password string) *domain.User {
			now := time.Now()
			u := &domain.User{ID: uuid.New(), HouseholdID: id, Name: kind + " " + label, Email: kind + "-" + label + "@teste.local",
				PasswordHash: password, Role: role, CreatedAt: now, UpdatedAt: now}
			if err := users.Create(ctx, u); err != nil {
				t.Fatal(err)
			}
			return u
		}
		c := household{id: id, admin: newUser("admin", domain.UserRoleAdmin, string(hash)), member: newUser("morador", domain.UserRoleMember, "")}
		login, err := auth.Login(ctx, c.admin.Email, "senha123")
		if err != nil {
			t.Fatal(err)
		}
		c.adminToken = login.Token
		return c
	}
	f.a = newHousehold(domain.LegacyHouseholdID, "a")
	f.b = newHousehold(uuid.New(), "b")
	return f
}

// call faz a requisição como o admin da casa e devolve o status e o corpo.
func (f *twoHouseholds) call(c household, method, path string, body any) (int, []byte) {
	f.t.Helper()
	payload, err := json.Marshal(body)
	if err != nil {
		f.t.Fatal(err)
	}
	req := httptest.NewRequest(method, "/api/v1"+path, bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.adminToken)
	w := httptest.NewRecorder()
	f.router.ServeHTTP(w, req)
	return w.Code, w.Body.Bytes()
}

func (f *twoHouseholds) residents(c household) map[uuid.UUID]domain.User {
	f.t.Helper()
	code, body := f.call(c, http.MethodGet, "/users", nil)
	var list []domain.User
	if err := json.Unmarshal(body, &list); code != http.StatusOK || err != nil {
		f.t.Fatalf("GET /users: %d %s", code, body)
	}
	out := map[uuid.UUID]domain.User{}
	for _, u := range list {
		out[u.ID] = u
	}
	return out
}

func TestIsolation_Residents(t *testing.T) {
	f := newTwoHouseholds(t)

	for _, c := range []household{f.a, f.b} {
		got := f.residents(c)
		if len(got) != 2 || got[c.admin.ID].ID == uuid.Nil || got[c.member.ID].ID == uuid.Nil {
			t.Fatalf("lista devia ter só os moradores da casa: %+v", got)
		}
	}

	other := "/users/" + f.b.member.ID.String()
	for _, tc := range []struct {
		name, method, path string
		body               any
	}{
		{"editar", http.MethodPut, other, map[string]any{"name": "invadido", "new_password": "outra123"}},
		{"apagar", http.MethodDelete, other, nil},
		{"gerar código Telegram", http.MethodPost, other + "/telegram-token", nil},
		{"desvincular Telegram", http.MethodDelete, other + "/telegram", nil},
	} {
		if code, body := f.call(f.a, tc.method, tc.path, tc.body); code != http.StatusNotFound {
			t.Errorf("%s morador de outra casa: esperado 404, obtido %d: %s", tc.name, code, body)
		}
	}
	if got := f.residents(f.b)[f.b.member.ID]; got.Name != f.b.member.Name {
		t.Fatalf("morador da casa B foi alterado: %+v", got)
	}

	code, body := f.call(f.b, http.MethodPost, "/users", map[string]any{"name": "Novo B", "email": "novo-b@teste.local"})
	var created domain.User
	if err := json.Unmarshal(body, &created); code != http.StatusCreated || err != nil {
		t.Fatalf("POST /users: %d %s", code, body)
	}
	if _, ok := f.residents(f.b)[created.ID]; !ok {
		t.Fatal("morador criado não entrou na casa do admin")
	}
	if _, ok := f.residents(f.a)[created.ID]; ok {
		t.Fatal("morador criado apareceu na outra casa")
	}

	// A própria casa segue gerenciável.
	own := "/users/" + created.ID.String()
	if code, body := f.call(f.b, http.MethodPost, own+"/telegram-token", nil); code != http.StatusOK {
		t.Fatalf("código Telegram: %d %s", code, body)
	}
	if code, body := f.call(f.b, http.MethodDelete, own+"/telegram", nil); code != http.StatusOK {
		t.Fatalf("desvincular: %d %s", code, body)
	}
	if code, body := f.call(f.b, http.MethodDelete, own, nil); code != http.StatusOK {
		t.Fatalf("apagar: %d %s", code, body)
	}
}

func TestIsolation_LastAdminCountsOnlyTheHousehold(t *testing.T) {
	f := newTwoHouseholds(t)
	self := "/users/" + f.b.admin.ID.String()
	demote := map[string]any{"name": f.b.admin.Name, "email": f.b.admin.Email, "role": domain.UserRoleMember}
	block := map[string]any{"name": f.b.admin.Name, "email": f.b.admin.Email, "is_blocked": true}

	// A casa A tem admin, mas não conta para a casa B.
	for name, call := range map[string]struct {
		method string
		body   any
	}{"rebaixar": {http.MethodPut, demote}, "bloquear": {http.MethodPut, block}, "apagar": {http.MethodDelete, nil}} {
		if code, body := f.call(f.b, call.method, self, call.body); code != http.StatusConflict {
			t.Errorf("%s o último admin: esperado 409, obtido %d: %s", name, code, body)
		}
	}

	code, body := f.call(f.b, http.MethodPost, "/users", map[string]any{
		"name": "Segundo", "email": "segundo-b@teste.local", "password": "senha123", "role": domain.UserRoleAdmin})
	if code != http.StatusCreated {
		t.Fatalf("POST /users: %d %s", code, body)
	}
	if code, body := f.call(f.b, http.MethodPut, self, demote); code != http.StatusOK {
		t.Fatalf("com outro admin, rebaixar devia funcionar: %d %s", code, body)
	}
}

// Mesmo com a casa legada sem admin, o setup sem login não toma a conta de um morador de outra casa.
func TestIsolation_SetupAdminDoesNotTakeOverOtherHousehold(t *testing.T) {
	f := newTwoHouseholds(t)
	if _, err := f.pool.Exec(context.Background(), `UPDATE household_users SET role = 'MEMBER' WHERE id = $1`, f.a.admin.ID); err != nil {
		t.Fatal(err)
	}

	code, body := f.call(f.a, http.MethodPost, "/auth/setup-admin", map[string]any{"name": "Intruso", "email": f.b.member.Email, "password": "tomada123"})
	if code != http.StatusBadRequest {
		t.Fatalf("esperado 400, obtido %d: %s", code, body)
	}
	if got := f.residents(f.b)[f.b.member.ID]; got.Name != f.b.member.Name || got.Role != domain.UserRoleMember {
		t.Fatalf("morador da casa B foi alterado: %+v", got)
	}
}
