package http

import (
	"context"
	stderrors "errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/model"
	appErrors "github.com/trallerdsI/beer-evaluation-api/pkg/errors"
)

type breweryUsecaseStub struct {
	listFn   func(context.Context, string, int, int) ([]model.Brewery, int, error)
	getFn    func(context.Context, string) (model.Brewery, error)
	createFn func(context.Context, *model.Brewery) error
	updateFn func(context.Context, string, *model.Brewery) error
}

func (s breweryUsecaseStub) List(ctx context.Context, query string, page, pageSize int) ([]model.Brewery, int, error) {
	return s.listFn(ctx, query, page, pageSize)
}

func (s breweryUsecaseStub) GetByID(ctx context.Context, id string) (model.Brewery, error) {
	return s.getFn(ctx, id)
}

func (s breweryUsecaseStub) Create(ctx context.Context, brewery *model.Brewery) error {
	return s.createFn(ctx, brewery)
}

func (s breweryUsecaseStub) Update(ctx context.Context, id string, brewery *model.Brewery) error {
	return s.updateFn(ctx, id, brewery)
}

func TestBreweryControllerListSearchAndPagination(t *testing.T) {
	brewery := model.Brewery{ID: "550e8400-e29b-41d4-a716-446655440000", Name: "Brewery", IsActive: false}
	var gotQuery string
	var gotPage, gotPageSize int
	controller := NewBreweryController(breweryUsecaseStub{
		listFn: func(_ context.Context, query string, page, pageSize int) ([]model.Brewery, int, error) {
			gotQuery, gotPage, gotPageSize = query, page, pageSize
			return []model.Brewery{brewery}, 51, nil
		},
	}, nil)

	req := httptest.NewRequest(http.MethodGet, "/api/v1/breweries?q=%20ipa%20&page=2&pageSize=500", nil)
	rec := httptest.NewRecorder()
	controller.List(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, "ipa", gotQuery)
	require.Equal(t, 2, gotPage)
	require.Equal(t, 50, gotPageSize)
	require.Contains(t, rec.Body.String(), `"total":51`)
	require.Contains(t, rec.Body.String(), `"pageSize":50`)
	require.Contains(t, rec.Body.String(), `"isActive":false`)
	require.NotContains(t, rec.Body.String(), `"beers"`)
}

func TestBreweryControllerGetByIDRejectsInvalidUUID(t *testing.T) {
	controller := NewBreweryController(breweryUsecaseStub{}, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/breweries/not-a-uuid", nil)
	req.SetPathValue("id", "not-a-uuid")
	rec := httptest.NewRecorder()

	controller.GetByID(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	require.Contains(t, rec.Body.String(), `"code":"validation_failed"`)
}

func TestBreweryControllerListRejectsLongSearch(t *testing.T) {
	controller := NewBreweryController(breweryUsecaseStub{}, nil)
	req := httptest.NewRequest(http.MethodGet, "/api/v1/breweries?q="+strings.Repeat("x", 101), nil)
	rec := httptest.NewRecorder()

	controller.List(rec, req)

	require.Equal(t, http.StatusBadRequest, rec.Code)
	require.Contains(t, rec.Body.String(), `"field":"busca"`)
}

func TestBreweryControllerCreateValidatesAndReturnsCreatedBrewery(t *testing.T) {
	var created model.Brewery
	createCalls := 0
	controller := NewBreweryController(breweryUsecaseStub{
		createFn: func(_ context.Context, brewery *model.Brewery) error {
			createCalls++
			brewery.ID = "550e8400-e29b-41d4-a716-446655440000"
			brewery.IsActive = true
			brewery.CreatedAt = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
			created = *brewery
			return nil
		},
	}, nil)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/breweries", strings.NewReader(`{"name":" Test Brewery ","website":"https://example.com"}`))
	rec := httptest.NewRecorder()

	controller.Create(rec, req)

	require.Equal(t, http.StatusCreated, rec.Code)
	require.Equal(t, " Test Brewery ", created.Name)
	require.Equal(t, "https://example.com", *created.Website)
	require.Contains(t, rec.Body.String(), `"isActive":true`)

	invalid := httptest.NewRequest(http.MethodPost, "/api/v1/breweries", strings.NewReader(`{"name":""}`))
	invalidRec := httptest.NewRecorder()
	controller.Create(invalidRec, invalid)
	require.Equal(t, http.StatusBadRequest, invalidRec.Code)
	require.Contains(t, invalidRec.Body.String(), `"code":"validation_failed"`)
	require.Contains(t, invalidRec.Body.String(), `"field":"nome"`)

	invalidWebsite := httptest.NewRequest(http.MethodPost, "/api/v1/breweries", strings.NewReader(`{"name":"Brewery","website":"not-a-url"}`))
	invalidWebsiteRec := httptest.NewRecorder()
	controller.Create(invalidWebsiteRec, invalidWebsite)
	require.Equal(t, http.StatusBadRequest, invalidWebsiteRec.Code)
	require.Equal(t, 1, createCalls)
}

func TestBreweryControllerUpdateReturnsProblemDetail(t *testing.T) {
	controller := NewBreweryController(breweryUsecaseStub{
		updateFn: func(context.Context, string, *model.Brewery) error {
			return appErrors.NewAppError(http.StatusNotFound, "brewery not found", nil)
		},
	}, nil)
	req := httptest.NewRequest(http.MethodPut, "/api/v1/breweries/550e8400-e29b-41d4-a716-446655440000", strings.NewReader(`{"name":"Test Brewery"}`))
	req.SetPathValue("id", "550e8400-e29b-41d4-a716-446655440000")
	rec := httptest.NewRecorder()

	controller.Update(rec, req)

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	require.Contains(t, rec.Body.String(), `"detail":"brewery not found"`)
}

func TestBreweryControllerListErrorsAreProblemDetails(t *testing.T) {
	controller := NewBreweryController(breweryUsecaseStub{
		listFn: func(context.Context, string, int, int) ([]model.Brewery, int, error) {
			return nil, 0, appErrors.NewAppError(http.StatusServiceUnavailable, "database unavailable", stderrors.New("db down"))
		},
	}, nil)
	rec := httptest.NewRecorder()
	controller.List(rec, httptest.NewRequest(http.MethodGet, "/api/v1/breweries", nil))

	require.Equal(t, http.StatusServiceUnavailable, rec.Code)
	require.Equal(t, "application/problem+json", rec.Header().Get("Content-Type"))
	require.NotContains(t, rec.Body.String(), "db down")
}
