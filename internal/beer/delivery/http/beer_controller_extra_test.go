package http

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/trallerdsI/beer-evaluation-api/internal/beer/model"
	"github.com/trallerdsI/beer-evaluation-api/pkg/errors"

	"github.com/stretchr/testify/mock"
)

func TestSearchBeers(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		setupMock  func()
		wantStatus int
		wantBody   string
	}{
		{
			name:  "success",
			query: "/api/v1/beers/search?q=IPA&page=1&pageSize=10",
			setupMock: func() {
				mockBeerUsecase.On("SearchBeers", mock.Anything, model.BeerFilters{
					Query:    "IPA",
					Page:     1,
					PageSize: 10,
				}).Return([]model.Beer{{ID: "1", Name: "IPA"}}, 1, false, nil).Once()
			},
			wantStatus: http.StatusOK,
			wantBody:   `"beers"`,
		},
		{
			name:  "empty result",
			query: "/api/v1/beers/search?q=nonexistent",
			setupMock: func() {
				mockBeerUsecase.On("SearchBeers", mock.Anything, model.BeerFilters{
					Query:    "nonexistent",
					Page:     1,
					PageSize: 10,
				}).Return([]model.Beer{}, 0, false, nil).Once()
			},
			wantStatus: http.StatusOK,
			wantBody:   `"beers":[]`,
		},
		{
			name:  "propagates error",
			query: "/api/v1/beers/search?q=IPA",
			setupMock: func() {
				mockBeerUsecase.On("SearchBeers", mock.Anything, model.BeerFilters{
					Query:    "IPA",
					Page:     1,
					PageSize: 10,
				}).Return([]model.Beer{}, 0, false, errors.NewAppError(500, "db error", nil)).Once()
			},
			wantStatus: http.StatusInternalServerError,
			wantBody:   `"code":"internal_server_error"`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mockBeerUsecase = new(MockBeerUsecase)
			controller := NewBeerController(mockBeerUsecase, mockLogger, nil)
			tt.setupMock()

			req := httptest.NewRequest(http.MethodGet, tt.query, nil)
			rr := httptest.NewRecorder()
			controller.SearchBeers(rr, req)

			if rr.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d (body=%s)", rr.Code, tt.wantStatus, rr.Body.String())
			}
			if !strings.Contains(rr.Body.String(), tt.wantBody) {
				t.Fatalf("body %q does not contain %q", rr.Body.String(), tt.wantBody)
			}
		})
	}
}

func TestSearchBeersCombinesFiltersAndSort(t *testing.T) {
	mockBeerUsecase = new(MockBeerUsecase)
	controller := NewBeerController(mockBeerUsecase, mockLogger, nil)
	breweryID := "650e8400-e29b-41d4-a716-446655440000"
	fuzzy := false
	mockBeerUsecase.On("SearchBeers", mock.Anything, model.BeerFilters{
		Query:      "ipa",
		Style:      "IPA",
		Taste:      "Amargo",
		MinAlcohol: float64Ptr(4),
		MaxAlcohol: float64Ptr(6),
		BreweryID:  breweryID,
		SortBy:     "name",
		Page:       2,
		PageSize:   25,
		Fuzzy:      &fuzzy,
	}).Return([]model.Beer{{ID: "1", Name: "IPA"}}, 1, false, nil).Once()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/beers/search?q=ipa&style=%20IPA%20&taste=%20Amargo%20&minAlcohol=4&maxAlcohol=6&breweryId="+breweryID+"&sort=name&page=2&limit=25&fuzzy=false", nil)
	rr := httptest.NewRecorder()
	controller.SearchBeers(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", rr.Code, http.StatusOK, rr.Body.String())
	}
	mockBeerUsecase.AssertExpectations(t)
}

func TestSearchBeersRejectsInvalidFilters(t *testing.T) {
	for _, query := range []string{
		"breweryId=invalid",
		"taste=unsupported",
		"sort=updatedBy",
		"page=0",
		"limit=abc",
		"style=" + strings.Repeat("x", 51),
		"minAlcohol=NaN",
		"minAlcohol=8&maxAlcohol=6",
		"fuzzy=maybe",
	} {
		t.Run(query, func(t *testing.T) {
			mockBeerUsecase = new(MockBeerUsecase)
			controller := NewBeerController(mockBeerUsecase, mockLogger, nil)
			req := httptest.NewRequest(http.MethodGet, "/api/v1/beers/search?"+query, nil)
			rr := httptest.NewRecorder()

			controller.SearchBeers(rr, req)

			if rr.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want %d (body=%s)", rr.Code, http.StatusBadRequest, rr.Body.String())
			}
			if rr.Header().Get("Content-Type") != "application/problem+json" {
				t.Fatalf("content type = %q, want application/problem+json", rr.Header().Get("Content-Type"))
			}
			mockBeerUsecase.AssertNotCalled(t, "SearchBeers", mock.Anything, mock.Anything)
		})
	}
}

func TestGetEnums(t *testing.T) {
	mockBeerUsecase = new(MockBeerUsecase)
	controller := NewBeerController(mockBeerUsecase, mockLogger, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/beers/enums", nil)
	rr := httptest.NewRecorder()
	controller.GetEnums(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
	if ct := rr.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("expected Content-Type application/json, got %q", ct)
	}

	var payload map[string][]string
	if err := json.Unmarshal(rr.Body.Bytes(), &payload); err != nil {
		t.Fatalf("response should be valid JSON, got %q: %v", rr.Body.String(), err)
	}
	if len(payload) == 0 {
		t.Fatal("expected enums payload to have data")
	}

	etag := rr.Header().Get("ETag")
	if etag == "" {
		t.Fatal("expected ETag header to be set")
	}
}

func TestGetHomeFeed(t *testing.T) {
	mockBeerUsecase = new(MockBeerUsecase)
	controller := NewBeerController(mockBeerUsecase, mockLogger, nil)

	mockBeerUsecase.On("GetPaginated", mock.Anything, 1, 20).Return([]model.Beer{}, 0, nil).Once()

	req := httptest.NewRequest(http.MethodGet, "/api/v1/feed", nil)
	req.SetPathValue("cursor", "")
	rr := httptest.NewRecorder()
	controller.GetHomeFeed(rr, req)

	if rr.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d", rr.Code)
	}
}

func TestSetPaginationLinks(t *testing.T) {
	tests := []struct {
		name     string
		base     string
		page     int
		pageSize int
		total    int
		want     string
	}{
		{"first page", "/api/v1/beers", 1, 10, 25, `rel="next"`},
		{"middle page", "/api/v1/beers", 2, 10, 25, `rel="next"`},
		{"last page", "/api/v1/beers", 3, 10, 25, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			w := httptest.NewRecorder()
			r := httptest.NewRequest(http.MethodGet, tt.base, nil)
			setPaginationLinks(w, r, tt.page, tt.pageSize, tt.total, tt.base)
			link := w.Header().Get("Link")
			if tt.want == "" {
				if link != "" {
					t.Errorf("expected empty Link header, got %q", link)
				}
				return
			}
			if !strings.Contains(link, tt.want) {
				t.Errorf("expected Link header to contain %q, got %q", tt.want, link)
			}
		})
	}
}

func TestGetAllBeers_PaginationAndCacheContract(t *testing.T) {
	mockBeerUsecase = new(MockBeerUsecase)
	mockBeerUsecase.On("GetPaginated", mock.Anything, 2, 2).
		Return([]model.Beer{{ID: "beer-1", Name: "IPA"}}, 5, nil).Twice()
	controller := NewBeerController(mockBeerUsecase, mockLogger, nil)

	request := httptest.NewRequest(http.MethodGet, "/api/v1/beers?page=2&pageSize=2", nil)
	request.Host = "api.example.test"
	response := httptest.NewRecorder()
	controller.GetAllBeers(response, request)

	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d (body=%s)", response.Code, http.StatusOK, response.Body.String())
	}
	if got := response.Header().Get("Content-Type"); got != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got)
	}
	if got := response.Header().Get("Cache-Control"); got != "public, max-age=30, must-revalidate" {
		t.Fatalf("Cache-Control = %q", got)
	}
	if response.Header().Get("ETag") == "" {
		t.Fatal("missing ETag")
	}
	link := response.Header().Get("Link")
	for _, relation := range []string{
		`<https://api.example.test/api/v1/beers?page=3&pageSize=2>; rel="next"`,
		`<https://api.example.test/api/v1/beers?page=3&pageSize=2>; rel="last"`,
	} {
		if !strings.Contains(link, relation) {
			t.Errorf("Link = %q, want relation %q", link, relation)
		}
	}

	var payload struct {
		Beers    []model.Beer `json:"beers"`
		Total    int          `json:"total"`
		Page     int          `json:"page"`
		PageSize int          `json:"pageSize"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode paginated beer response: %v", err)
	}
	if payload.Total != 5 || payload.Page != 2 || payload.PageSize != 2 || len(payload.Beers) != 1 {
		t.Fatalf("unexpected pagination payload: %+v", payload)
	}

	conditionalRequest := httptest.NewRequest(http.MethodGet, "/api/v1/beers?page=2&pageSize=2", nil)
	conditionalRequest.Host = request.Host
	conditionalRequest.Header.Set("If-None-Match", response.Header().Get("ETag"))
	notModified := httptest.NewRecorder()
	controller.GetAllBeers(notModified, conditionalRequest)

	if notModified.Code != http.StatusNotModified || notModified.Body.Len() != 0 {
		t.Fatalf("conditional response = status %d, body %q; want empty 304", notModified.Code, notModified.Body.String())
	}
	if got := notModified.Header().Get("Cache-Control"); got != "public, max-age=0, must-revalidate" {
		t.Fatalf("304 Cache-Control = %q", got)
	}
	mockBeerUsecase.AssertExpectations(t)
}
