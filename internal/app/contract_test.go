package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"log/slog"

	"github.com/trallerdsI/beer-evaluation-api/pkg/auth"
	"go.yaml.in/yaml/v3"
)

type contractSpec struct {
	Version    string                          `yaml:"openapi"`
	Paths      map[string]map[string]yaml.Node `yaml:"paths"`
	Components struct {
		Schemas map[string]contractSchema `yaml:"schemas"`
	} `yaml:"components"`
}

type contractSchema struct {
	Type       string                        `yaml:"type"`
	Required   []string                      `yaml:"required"`
	Properties map[string]contractSchemaProp `yaml:"properties"`
}

type contractSchemaProp struct {
	Type  string `yaml:"type"`
	Items struct {
		Enum []string `yaml:"enum"`
	} `yaml:"items"`
}

type contractOperation struct {
	Responses map[string]contractResponse `yaml:"responses"`
}

type contractResponse struct {
	Content map[string]contractMediaType `yaml:"content"`
	Headers map[string]yaml.Node         `yaml:"headers"`
}

type contractMediaType struct {
	Schema struct {
		Ref string `yaml:"$ref"`
	} `yaml:"schema"`
}

func newTestRouter(t *testing.T) http.Handler {
	t.Helper()
	t.Setenv("RATE_LIMIT_DISABLED", "true")
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelError}))
	return BuildRouterWithDBErr(nil, nil, logger)
}

func loadContractSpec(t *testing.T, router http.Handler) contractSpec {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/docs/openapi.yaml", nil)
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		t.Fatalf("OpenAPI status = %d, want %d", w.Code, http.StatusOK)
	}
	if got := w.Header().Get("Content-Type"); got != "application/yaml" {
		t.Fatalf("OpenAPI Content-Type = %q, want application/yaml", got)
	}

	var spec contractSpec
	if err := yaml.Unmarshal(w.Body.Bytes(), &spec); err != nil {
		t.Fatalf("decode OpenAPI document: %v", err)
	}
	if spec.Version == "" {
		t.Fatal("OpenAPI version is missing")
	}
	return spec
}

func assertOpenAPIResponse(t *testing.T, spec contractSpec, path, method, status, contentType, schemaRef string) contractResponse {
	t.Helper()
	pathItem, ok := spec.Paths[path]
	if !ok {
		t.Fatalf("OpenAPI path %q is missing", path)
	}
	operationNode, ok := pathItem[strings.ToLower(method)]
	if !ok {
		t.Fatalf("OpenAPI operation %s %s is missing", method, path)
	}
	var operation contractOperation
	if err := operationNode.Decode(&operation); err != nil {
		t.Fatalf("decode OpenAPI operation %s %s: %v", method, path, err)
	}
	response, ok := operation.Responses[status]
	if !ok {
		t.Fatalf("OpenAPI response %s for %s %s is missing", status, method, path)
	}
	if contentType != "" {
		media, ok := response.Content[contentType]
		if !ok {
			t.Fatalf("OpenAPI response %s for %s %s lacks %s content", status, method, path, contentType)
		}
		if schemaRef != "" && media.Schema.Ref != schemaRef {
			t.Fatalf("OpenAPI response schema = %q, want %q", media.Schema.Ref, schemaRef)
		}
	}
	return response
}

func assertProblemResponse(t *testing.T, response *httptest.ResponseRecorder, status int) {
	t.Helper()
	if response.Code != status {
		t.Fatalf("HTTP status = %d, want %d (body=%s)", response.Code, status, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q, want application/problem+json", got)
	}
	var problem struct {
		Type   string `json:"type"`
		Title  string `json:"title"`
		Status int    `json:"status"`
		Code   string `json:"code"`
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(response.Body).Decode(&problem); err != nil {
		t.Fatalf("decode Problem response: %v", err)
	}
	if problem.Type == "" || problem.Title == "" || problem.Code == "" || problem.Detail == "" {
		t.Fatalf("Problem response is missing required fields: %+v", problem)
	}
	if problem.Status != status {
		t.Fatalf("Problem status = %d, want %d", problem.Status, status)
	}
}

func contractRequest(t *testing.T, handler http.Handler, method, path, body string, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, req)
	return w
}

func TestContract_HealthCheck(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/health", nil)
	w := httptest.NewRecorder()

	router := newTestRouter(t)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("status code incorreto: esperado %d (liveness), obtido %d", http.StatusOK, w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type incorreto: esperado application/json, obtido %s", ct)
	}
	var resp map[string]interface{}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("resposta não é JSON válido: %v", err)
	}
	if resp["status"] != "alive" {
		t.Fatalf("esperado status 'alive' no liveness probe; obtido %v", resp["status"])
	}
	spec := loadContractSpec(t, router)
	assertOpenAPIResponse(t, spec, "/api/v1/health", http.MethodGet, "200", "application/json", "#/components/schemas/HealthResponse")
}

func TestContract_ReadyCheck(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/readyz", nil)
	w := httptest.NewRecorder()

	router := newTestRouter(t)
	router.ServeHTTP(w, req)

	if w.Code != http.StatusServiceUnavailable {
		t.Fatalf("status code incorreto: esperado %d (DB indisponível), obtido %d", http.StatusServiceUnavailable, w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type incorreto: esperado application/json, obtido %s", ct)
	}
	var resp map[string]interface{}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("resposta não é JSON válido: %v", err)
	}
	if resp["status"] != "not_ready" {
		t.Fatalf("esperado status 'not_ready' na resposta; obtido %v", resp["status"])
	}
	spec := loadContractSpec(t, router)
	assertOpenAPIResponse(t, spec, "/readyz", http.MethodGet, "503", "application/json", "#/components/schemas/HealthResponse")
}

func TestContract_OpenAPISpec(t *testing.T) {
	t.Run("GET /docs/openapi.yaml retorna spec", func(t *testing.T) {
		spec := loadContractSpec(t, newTestRouter(t))
		if spec.Version != "3.0.3" {
			t.Fatalf("OpenAPI version = %q, want 3.0.3", spec.Version)
		}
	})
}

func TestContract_OpenAPIProblemResponsesUseProblemMediaType(t *testing.T) {
	spec := loadContractSpec(t, newTestRouter(t))
	problemSchema, ok := spec.Components.Schemas["Problem"]
	if !ok {
		t.Fatal("OpenAPI Problem schema is missing")
	}
	required := make(map[string]bool, len(problemSchema.Required))
	for _, field := range problemSchema.Required {
		required[field] = true
	}
	for _, field := range []string{"type", "title", "status", "detail"} {
		if !required[field] {
			t.Errorf("OpenAPI Problem schema must require %q", field)
		}
	}

	for path, pathItem := range spec.Paths {
		for method, operationNode := range pathItem {
			switch strings.ToLower(method) {
			case "get", "post", "put", "patch", "delete", "options", "head", "trace":
			default:
				continue
			}
			var operation contractOperation
			if err := operationNode.Decode(&operation); err != nil {
				t.Errorf("decode OpenAPI operation %s %s: %v", method, path, err)
				continue
			}
			for status, response := range operation.Responses {
				for mediaType, media := range response.Content {
					if media.Schema.Ref == "#/components/schemas/Problem" && mediaType != "application/problem+json" {
						t.Errorf("%s %s response %s uses %q for Problem; want application/problem+json", method, path, status, mediaType)
					}
				}
			}
		}
	}
}

func TestContract_EnumsEndpoint(t *testing.T) {
	router := newTestRouter(t)
	spec := loadContractSpec(t, router)
	response200 := assertOpenAPIResponse(t, spec, "/api/v1/beers/enums", http.MethodGet, "200", "application/json", "#/components/schemas/EnumsResponse")
	response304 := assertOpenAPIResponse(t, spec, "/api/v1/beers/enums", http.MethodGet, "304", "", "")
	if _, ok := response200.Headers["ETag"]; !ok {
		t.Fatal("OpenAPI enum response is missing the ETag header")
	}
	if _, ok := response200.Headers["Cache-Control"]; !ok {
		t.Fatal("OpenAPI enum response is missing the Cache-Control header")
	}
	if _, ok := response304.Headers["ETag"]; !ok {
		t.Fatal("OpenAPI enum 304 response is missing the ETag header")
	}
	if _, ok := response304.Headers["Cache-Control"]; !ok {
		t.Fatal("OpenAPI enum 304 response is missing the Cache-Control header")
	}

	w := contractRequest(t, router, http.MethodGet, "/api/v1/beers/enums", "", nil)

	if w.Code != http.StatusOK {
		t.Fatalf("status code incorreto: esperado %d, obtido %d", http.StatusOK, w.Code)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type incorreto: esperado application/json, obtido %s", ct)
	}
	var resp map[string][]string
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("resposta não é JSON válido: %v", err)
	}
	enumSchema := spec.Components.Schemas["EnumsResponse"]
	if enumSchema.Type != "object" {
		t.Fatalf("EnumsResponse type = %q, want object", enumSchema.Type)
	}
	for field, property := range enumSchema.Properties {
		values, ok := resp[field]
		if !ok {
			t.Errorf("resposta de enums não contém o campo documentado %q", field)
			continue
		}
		if property.Type != "array" {
			t.Errorf("EnumsResponse.%s type = %q, want array", field, property.Type)
			continue
		}
		allowed := make(map[string]bool, len(property.Items.Enum))
		for _, value := range property.Items.Enum {
			allowed[value] = true
		}
		for _, value := range values {
			if len(allowed) > 0 && !allowed[value] {
				t.Errorf("EnumsResponse.%s value %q is not in the OpenAPI enum", field, value)
			}
		}
	}
	taste, ok := resp["taste"]
	if !ok || len(taste) == 0 {
		t.Fatal("resposta de enums deve conter valores para 'taste'")
	}
	flavor := resp["flavor"]
	if len(taste) != len(flavor) {
		t.Fatal("'taste' e o alias legado 'flavor' devem conter os mesmos valores")
	}
	for i := range taste {
		if taste[i] != flavor[i] {
			t.Fatal("'taste' e o alias legado 'flavor' devem conter os mesmos valores")
		}
	}
	if w.Header().Get("ETag") == "" {
		t.Fatal("resposta de enums deve incluir ETag")
	}
	if got := w.Header().Get("Cache-Control"); got != "public, max-age=3600, must-revalidate" {
		t.Fatalf("Cache-Control = %q, want public enum cache policy", got)
	}
	etag := w.Header().Get("ETag")
	notModified := contractRequest(t, router, http.MethodGet, "/api/v1/beers/enums", "", map[string]string{"If-None-Match": etag})
	if notModified.Code != http.StatusNotModified || notModified.Body.Len() != 0 {
		t.Fatalf("conditional enum response = status %d, body %q; want empty 304", notModified.Code, notModified.Body.String())
	}
	if got := notModified.Header().Get("ETag"); got != etag {
		t.Fatalf("304 ETag = %q, want %q", got, etag)
	}
}

func TestContract_BeerListPaginationIsDocumented(t *testing.T) {
	spec := loadContractSpec(t, newTestRouter(t))
	response200 := assertOpenAPIResponse(t, spec, "/api/v1/beers", http.MethodGet, "200", "application/json", "#/components/schemas/BeerListResponse")
	response304 := assertOpenAPIResponse(t, spec, "/api/v1/beers", http.MethodGet, "304", "", "")
	for name, response := range map[string]contractResponse{"200": response200, "304": response304} {
		for _, header := range []string{"ETag", "Cache-Control"} {
			if _, ok := response.Headers[header]; !ok {
				t.Errorf("OpenAPI beer list response %s is missing %s header", name, header)
			}
		}
	}
	if _, ok := response200.Headers["Link"]; !ok {
		t.Fatal("OpenAPI beer list response is missing the Link pagination header")
	}
}

func TestContract_InvalidPublicRequestReturnsProblemDetails(t *testing.T) {
	router := newTestRouter(t)
	spec := loadContractSpec(t, router)
	response := contractRequest(t, router, http.MethodGet, "/api/v1/places/autocomplete?input=ab", "", nil)
	assertProblemResponse(t, response, http.StatusBadRequest)
	assertOpenAPIResponse(t, spec, "/api/v1/places/autocomplete", http.MethodGet, "400", "application/problem+json", "#/components/schemas/Problem")
}

func TestContract_DataRoutes_UnavailableWhenDBIsNil(t *testing.T) {
	tests := []struct {
		method   string
		path     string
		specPath string
		body     string
	}{
		{http.MethodGet, "/api/v1/beers", "/api/v1/beers", ""},
		{http.MethodGet, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000", "/api/v1/beers/{id}", ""},
		{http.MethodPost, "/api/v1/users/login", "/api/v1/users/login", `{"email":"a@b.com","password":"x"}`},
		{http.MethodPost, "/api/v1/users/oauth", "/api/v1/users/oauth", `{"provider":"google","id_token":"x"}`},
		{http.MethodGet, "/api/v1/stats", "/api/v1/stats", ""},
	}
	router := newTestRouter(t)
	spec := loadContractSpec(t, router)

	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			w := contractRequest(t, router, tt.method, tt.path, tt.body, nil)
			assertProblemResponse(t, w, http.StatusServiceUnavailable)
			assertOpenAPIResponse(t, spec, tt.specPath, tt.method, "503", "application/problem+json", "#/components/schemas/Problem")
		})
	}
}

func TestContract_CreateBeer_RequiresAuthentication(t *testing.T) {
	router := newTestRouter(t)
	spec := loadContractSpec(t, router)
	w := contractRequest(t, router, http.MethodPost, "/api/v1/beers", `{"name":"Test Beer","style":"IPA"}`, nil)
	assertProblemResponse(t, w, http.StatusUnauthorized)
	assertOpenAPIResponse(t, spec, "/api/v1/beers", http.MethodPost, "401", "application/problem+json", "#/components/schemas/Problem")
}

func TestContract_ProtectedRoutesReturnDocumentedAuthorizationProblems(t *testing.T) {
	router := newTestRouter(t)
	spec := loadContractSpec(t, router)
	token, err := auth.GenerateToken("contract-user", "user")
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		method    string
		path      string
		specPath  string
		forbidden bool
	}{
		{http.MethodDelete, "/api/v1/beers/550e8400-e29b-41d4-a716-446655440000", "/api/v1/beers/{id}", true},
		{http.MethodGet, "/api/v1/admin/stats", "/api/v1/admin/stats", true},
		{http.MethodGet, "/api/v1/admin/reports", "/api/v1/admin/reports", true},
		{http.MethodGet, "/api/v1/users/550e8400-e29b-41d4-a716-446655440000", "/api/v1/users/{id}", false},
	}
	for _, tt := range tests {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			unauthenticated := contractRequest(t, router, tt.method, tt.path, "", nil)
			assertProblemResponse(t, unauthenticated, http.StatusUnauthorized)
			assertOpenAPIResponse(t, spec, tt.specPath, tt.method, "401", "application/problem+json", "#/components/schemas/Problem")

			if tt.forbidden {
				authenticated := contractRequest(t, router, tt.method, tt.path, "", map[string]string{
					"Authorization": "Bearer " + token,
				})
				assertProblemResponse(t, authenticated, http.StatusForbidden)
				assertOpenAPIResponse(t, spec, tt.specPath, tt.method, "403", "application/problem+json", "#/components/schemas/Problem")
			}
		})
	}
}
