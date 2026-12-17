package app

import (
	"bytes"
	"context"
	"database/sql"
	"embed"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"log/slog"

	"github.com/trallerdsI/beer-evaluation-api/pkg/auth"
)

func TestResolveDBConnStringPrefersExplicitEnvVars(t *testing.T) {
	os.Unsetenv("DB_CONN_STRING")
	os.Unsetenv("DBConnString")
	os.Unsetenv("POSTGRES_URL_NON_POOLING")
	os.Unsetenv("POSTGRES_URL")

	t.Setenv("DB_USER", "custom_user")
	t.Setenv("DB_PASSWORD", "p@ss")
	t.Setenv("DB_HOST", "db.example.com")
	t.Setenv("DB_PORT", "5433")
	t.Setenv("DB_NAME", "app_db")
	t.Setenv("DB_SSLMODE", "require")

	got := resolveDBConnString()
	want := "postgres://custom_user:p%40ss@db.example.com:5433/app_db?sslmode=require"
	if got != want {
		t.Fatalf("composed DSN = %q, want %q", got, want)
	}
}

func TestResolveDBConnStringFallsBackToDBConnString(t *testing.T) {
	os.Unsetenv("DB_CONN_STRING")
	os.Unsetenv("POSTGRES_URL_NON_POOLING")
	os.Unsetenv("POSTGRES_URL")

	t.Setenv("DBConnString", "postgres://fallback:pass@host:5432/db?sslmode=require")

	got := resolveDBConnString()
	want := "postgres://fallback:pass@host:5432/db?sslmode=require"
	if got != want {
		t.Fatalf("expected DBConnString fallback, got %q", got)
	}
}

func TestResolveDBConnStringReturnsEmptyWhenMissingUserOrDB(t *testing.T) {
	os.Unsetenv("DB_CONN_STRING")
	os.Unsetenv("DBConnString")
	os.Unsetenv("POSTGRES_URL_NON_POOLING")
	os.Unsetenv("POSTGRES_URL")
	os.Unsetenv("DB_USER")
	os.Unsetenv("POSTGRES_USER")
	os.Unsetenv("DB_NAME")
	os.Unsetenv("POSTGRES_DATABASE")

	if got := resolveDBConnString(); got != "" {
		t.Fatalf("expected empty DSN when user and db are missing, got %q", got)
	}
}

func TestReadMigrationSQLSupportsEmbeddedFiles(t *testing.T) {
	data, err := readMigrationSQL("migrations/create_beers_table.sql")
	if err != nil {
		t.Fatalf("expected embedded migration to be readable, got error: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("expected embedded migration contents to be non-empty")
	}
	if !bytes.Contains(data, []byte("CREATE TABLE IF NOT EXISTS beers")) {
		t.Fatalf("expected embedded migration to contain beers table creation statement")
	}
}

func TestExecuteSQLFile_ReadsFromEmbed(t *testing.T) {
	data, err := readMigrationSQL("create_beers_table.sql")
	if err != nil {
		t.Fatalf("readMigrationSQL: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("expected non-empty SQL content")
	}
}

func TestMaskPassword(t *testing.T) {
	cases := []struct {
		input string
		want  string
	}{
		{"postgres://user:secret@host:5432/db", "postgres://****@host:5432/db"},
		{"postgres://host:5432/db", "***masked***"},
		{"invalid", "***masked***"},
		{"postgres://u:p@h:5432/d", "postgres://****@h:5432/d"},
		{"postgres://user@host/db", "postgres://****@host/db"},
	}
	for _, tc := range cases {
		if got := maskPassword(tc.input); got != tc.want {
			t.Fatalf("maskPassword(%q) = %q, want %q", tc.input, got, tc.want)
		}
	}
}

func TestMaxConnsFromEnv(t *testing.T) {
	t.Setenv("DB_MAX_OPEN_CONNS", "20")
	if got := maxOpenConns(); got != 20 {
		t.Fatalf("expected 20, got %d", got)
	}
	t.Setenv("DB_MAX_OPEN_CONNS", "0")
	if got := maxOpenConns(); got != 10 {
		t.Fatalf("expected default 10, got %d", got)
	}
}

func TestMaxIdleConnsFromEnv(t *testing.T) {
	t.Setenv("DB_MAX_IDLE_CONNS", "3")
	if got := maxIdleConns(); got != 3 {
		t.Fatalf("expected 3, got %d", got)
	}
	t.Setenv("DB_MAX_IDLE_CONNS", "0")
	if got := maxIdleConns(); got != 5 {
		t.Fatalf("expected default 5, got %d", got)
	}
}

func TestDocsHandlerReturnsHTML(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/docs", nil)
	docsHandler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("expected text/html content type, got %q", ct)
	}
	if !bytes.Contains(rr.Body.Bytes(), []byte("swagger-ui")) {
		t.Fatalf("expected swagger-ui in body")
	}
}

func TestOpenapiSpecHandlerReturnsYAML(t *testing.T) {
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/docs/openapi.yaml", nil)
	openapiSpecHandler().ServeHTTP(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/yaml" {
		t.Fatalf("expected application/yaml, got %q", ct)
	}
	if len(rr.Body.Bytes()) == 0 {
		t.Fatal("expected non-empty openapi body")
	}
}

func TestOpenapiSpecHandlerMissingFile(t *testing.T) {
	orig := embeddedOpenAPI
	defer func() { embeddedOpenAPI = orig }()
	embeddedOpenAPI = embed.FS{}

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/docs/openapi.yaml", nil)
	openapiSpecHandler().ServeHTTP(rr, req)

	if rr.Code != http.StatusNotFound {
		t.Fatalf("expected 404 when openapi missing, got %d", rr.Code)
	}
}

func TestBuildRouterWithDBErr_NilDB_Returns503ForDataRoutes(t *testing.T) {
	logger := testLogger(t)
	handler := BuildRouterWithDBErr(nil, sql.ErrConnDone, logger)

	dataEndpoints := []string{
		"/api/v1/beers",
		"/api/v1/breweries",
		"/api/v1/breweries/550e8400-e29b-41d4-a716-446655440000",
		"/api/v1/stats",
	}
	for _, ep := range dataEndpoints {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, ep, nil)
		handler.ServeHTTP(rr, req)

		if rr.Code != http.StatusServiceUnavailable {
			t.Fatalf("%s: expected 503, got %d", ep, rr.Code)
		}
	}
}

func TestProtectedRoutesAuthorizationMatrix(t *testing.T) {
	t.Setenv("RATE_LIMIT_DISABLED", "true")
	userToken, err := auth.GenerateToken("user-1", "user")
	if err != nil {
		t.Fatal(err)
	}
	handler := BuildRouterWithDBErr(nil, nil, testLogger(t))
	routes := []struct {
		method    string
		path      string
		body      string
		adminOnly bool
	}{
		{http.MethodPost, "/api/v1/beers", `{}`, false},
		{http.MethodPut, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000", `{}`, false},
		{http.MethodDelete, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000", "", true},
		{http.MethodGet, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/events", "", true},
		{http.MethodPost, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/comments", `{}`, false},
		{http.MethodDelete, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/comments/550e8400-e29b-41d4-a716-446655440001", "", true},
		{http.MethodPost, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/comments/550e8400-e29b-41d4-a716-446655440001/like", `{}`, false},
		{http.MethodPost, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/reports", `{}`, false},
		{http.MethodPost, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/deletion-requests", `{}`, false},
		{http.MethodGet, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/reports", "", true},
		{http.MethodGet, "/api/v1/admin/reports", "", true},
		{http.MethodPatch, "/api/v1/admin/reports/550e8400-e29b-41d4-a716-446655440001", `{}`, true},
		{http.MethodGet, "/api/v1/admin/deletion-requests", "", true},
		{http.MethodPatch, "/api/v1/admin/deletion-requests/550e8400-e29b-41d4-a716-446655440001", `{}`, true},
		{http.MethodPost, "/api/v1/breweries", `{}`, true},
		{http.MethodPut, "/api/v1/breweries/550e8400-e29b-41d4-a716-446655440000", `{}`, true},
		{http.MethodGet, "/api/v1/admin/stats", "", true},
		{http.MethodGet, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000", "", false},
		{http.MethodPut, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000", `{}`, false},
		{http.MethodDelete, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000", "", false},
		{http.MethodPost, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000/push/subscribe", `{}`, false},
		{http.MethodPost, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000/push/unsubscribe", `{}`, false},
		{http.MethodPost, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000/push/fcm/register", `{}`, false},
		{http.MethodPost, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000/push/fcm/unregister", `{}`, false},
		{http.MethodGet, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000/push", "", false},
		{http.MethodGet, "/api/v1/users/me/stats", "", false},
	}
	for _, route := range routes {
		t.Run(route.method+" "+route.path, func(t *testing.T) {
			request := func(token string) *httptest.ResponseRecorder {
				req := httptest.NewRequest(route.method, route.path, strings.NewReader(route.body))
				if route.body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				if token != "" {
					req.Header.Set("Authorization", "Bearer "+token)
				}
				response := httptest.NewRecorder()
				handler.ServeHTTP(response, req)
				return response
			}

			unauthenticated := request("")
			if unauthenticated.Code != http.StatusUnauthorized {
				t.Fatalf("unauthenticated status = %d, want %d", unauthenticated.Code, http.StatusUnauthorized)
			}

			if route.adminOnly {
				forbidden := request(userToken)
				if forbidden.Code != http.StatusForbidden {
					t.Fatalf("non-admin status = %d, want %d (body=%s)", forbidden.Code, http.StatusForbidden, forbidden.Body.String())
				}
			}
		})
	}
}

func TestDeletedAccountTokenIsRejectedByAuthenticatedRoutes(t *testing.T) {
	t.Setenv("RATE_LIMIT_DISABLED", "true")
	token, err := auth.GenerateToken("deleted-user", "user")
	if err != nil {
		t.Fatal(err)
	}
	active := true
	handler := buildRouterWithUserLookup(nil, nil, testLogger(t), func(context.Context, string) (bool, error) {
		return active, nil
	})
	request := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000/reports", strings.NewReader(`{"reason":"invalid"}`))
		req.Header.Set("Authorization", "Bearer "+token)
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
		return response
	}

	if response := request(); response.Code != http.StatusBadRequest {
		t.Fatalf("active account status = %d, want %d", response.Code, http.StatusBadRequest)
	}
	active = false
	if response := request(); response.Code != http.StatusUnauthorized {
		t.Fatalf("deleted account status = %d, want %d", response.Code, http.StatusUnauthorized)
	}
}

func TestReportRateLimitIsSharedAcrossRequests(t *testing.T) {
	t.Setenv("RATE_LIMIT_DISABLED", "false")
	token, err := auth.GenerateToken("rate-limit-user", "user")
	if err != nil {
		t.Fatal(err)
	}
	handler := buildRouterWithUserLookup(nil, nil, testLogger(t), func(context.Context, string) (bool, error) {
		return true, nil
	})
	for i := 1; i <= 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/beers/beer-1/reports", strings.NewReader(`{"reason":"invalid"}`))
		req.RemoteAddr = "198.51.100.91:12345"
		req.Header.Set("Authorization", "Bearer "+token)
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		want := http.StatusBadRequest
		if i == 6 {
			want = http.StatusTooManyRequests
		}
		if rr.Code != want {
			t.Fatalf("request %d status = %d, want %d (body=%s)", i, rr.Code, want, rr.Body.String())
		}
	}
}

func TestLoginRouteRateLimit(t *testing.T) {
	t.Setenv("RATE_LIMIT_DISABLED", "false")
	handler := BuildRouterWithDBErr(nil, nil, testLogger(t))
	for i := 1; i <= 6; i++ {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/users/login", strings.NewReader(`{}`))
		req.RemoteAddr = "198.51.100.92:12345"
		rr := httptest.NewRecorder()
		handler.ServeHTTP(rr, req)

		if i == 6 && rr.Code != http.StatusTooManyRequests {
			t.Fatalf("request %d status = %d, want %d (body=%s)", i, rr.Code, http.StatusTooManyRequests, rr.Body.String())
		}
		if i < 6 && rr.Code == http.StatusTooManyRequests {
			t.Fatalf("request %d unexpectedly rate limited", i)
		}
	}
}

func TestBuildRouterWithDBErr_NilDB_OperationalEndpoints(t *testing.T) {
	logger := testLogger(t)
	handler := BuildRouterWithDBErr(nil, sql.ErrConnDone, logger)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	handler.ServeHTTP(rr, req)

	if rr.Code != http.StatusOK && rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("health: expected 200 or 503, got %d", rr.Code)
	}
}

func TestPlacesAutocompleteRouteRequiresBackendAPIKey(t *testing.T) {
	t.Setenv("GOOGLE_PLACES_API_KEY", "")
	handler := BuildRouterWithDBErr(nil, nil, testLogger(t))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/places/autocomplete?input=bar", nil)
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body = %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "places_not_configured") {
		t.Fatalf("response missing configuration error code: %s", rec.Body.String())
	}
}

func testLogger(t *testing.T) *slog.Logger {
	t.Helper()
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
}
