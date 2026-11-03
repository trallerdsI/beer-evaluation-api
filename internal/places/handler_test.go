package places

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestAutocompleteReturnsSuggestionsAndUsesDefaultLocale(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("provider method = %s, want POST", r.Method)
		}
		if got := r.Header.Get("X-Goog-Api-Key"); got != "backend-secret" {
			t.Errorf("provider API key header = %q", got)
		}
		if strings.Contains(r.URL.String(), "backend-secret") {
			t.Fatal("API key must not be sent in the URL")
		}
		var got googleRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode provider request: %v", err)
		}
		if got.Input != "cervejaria centro" || got.SessionToken != "session-uuid" {
			t.Errorf("provider request = %+v", got)
		}
		if got.LanguageCode != "pt-BR" || len(got.IncludedRegionCodes) != 1 || got.IncludedRegionCodes[0] != "BR" {
			t.Errorf("provider locale = %+v", got)
		}
		if got.MaxResultCount != maxSuggestions {
			t.Errorf("maxResultCount = %d, want %d", got.MaxResultCount, maxSuggestions)
		}
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"suggestions":[{"placePrediction":{"placeId":"place-123","text":{"text":"Cervejaria do Centro, São Paulo"},"structuredFormat":{"mainText":{"text":"Cervejaria do Centro"},"secondaryText":{"text":"São Paulo"}}}}]}`)
	}))
	defer server.Close()

	handler := NewHandler("backend-secret", server.Client(), slog.New(slog.NewTextHandler(io.Discard, nil)))
	handler.endpoint = server.URL
	req := httptest.NewRequest(http.MethodGet, "/api/v1/places/autocomplete?input=cervejaria+centro&sessionToken=session-uuid", nil)
	rec := httptest.NewRecorder()
	handler.Autocomplete(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var result autocompleteResponse
	if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(result.Suggestions) != 1 {
		t.Fatalf("suggestion count = %d, want 1", len(result.Suggestions))
	}
	got := result.Suggestions[0]
	if got.PlaceID != "place-123" || got.Name != "Cervejaria do Centro" || got.Address != "São Paulo" {
		t.Errorf("suggestion = %+v", got)
	}
	mapURL, err := url.Parse(got.MapURL)
	if err != nil {
		t.Fatalf("parse map URL: %v", err)
	}
	if mapURL.Host != "www.google.com" || mapURL.Path != "/maps/search/" ||
		mapURL.Query().Get("api") != "1" || mapURL.Query().Get("query_place_id") != "place-123" {
		t.Errorf("map URL = %q", got.MapURL)
	}
}

func TestAutocompleteReturnsEmptySuggestions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"suggestions":[]}`)
	}))
	defer server.Close()

	handler := NewHandler("key", server.Client(), nil)
	handler.endpoint = server.URL
	req := httptest.NewRequest(http.MethodGet, "/api/v1/places/autocomplete?input=xyz", nil)
	rec := httptest.NewRecorder()
	handler.Autocomplete(rec, req)

	if rec.Code != http.StatusOK || !bytes.Contains(rec.Body.Bytes(), []byte(`"suggestions":[]`)) {
		t.Fatalf("response = %d %s, want empty suggestions", rec.Code, rec.Body.String())
	}
}

func TestAutocompleteRejectsInvalidInputAndLocale(t *testing.T) {
	var called atomic.Bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		called.Store(true)
		io.WriteString(w, `{"suggestions":[]}`)
	}))
	defer server.Close()

	handler := NewHandler("key", server.Client(), nil)
	handler.endpoint = server.URL
	for _, target := range []string{
		"/api/v1/places/autocomplete?input=ab",
		"/api/v1/places/autocomplete?input=" + strings.Repeat("a", maxInputLength+1),
		"/api/v1/places/autocomplete?input=abc&languageCode=pt_BR",
		"/api/v1/places/autocomplete?input=abc&regionCode=BR1",
	} {
		rec := httptest.NewRecorder()
		handler.Autocomplete(rec, httptest.NewRequest(http.MethodGet, target, nil))
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400; body=%s", target, rec.Code, rec.Body.String())
		}
	}
	if called.Load() {
		t.Fatal("provider must not be called for invalid requests")
	}
}

func TestAutocompleteProviderFailureReturnsSafeError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "provider response includes private detail", http.StatusInternalServerError)
	}))
	defer server.Close()

	var logs bytes.Buffer
	handler := NewHandler("backend-secret", server.Client(), slog.New(slog.NewTextHandler(&logs, nil)))
	handler.endpoint = server.URL
	rec := httptest.NewRecorder()
	handler.Autocomplete(rec, httptest.NewRequest(http.MethodGet, "/api/v1/places/autocomplete?input=bar", nil))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	for _, secret := range []string{"backend-secret", "provider response includes private detail"} {
		if strings.Contains(rec.Body.String(), secret) || strings.Contains(logs.String(), secret) {
			t.Errorf("sensitive provider data was exposed: %q", secret)
		}
	}
	if !strings.Contains(rec.Body.String(), "places_provider_unavailable") {
		t.Errorf("response missing provider error code: %s", rec.Body.String())
	}
}

func TestAutocompleteDoesNotForwardAPIKeyAcrossRedirects(t *testing.T) {
	var redirected atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		redirected.Store(true)
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	source := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusTemporaryRedirect)
	}))
	defer source.Close()

	handler := NewHandler("backend-secret", source.Client(), nil)
	handler.endpoint = source.URL
	rec := httptest.NewRecorder()
	handler.Autocomplete(rec, httptest.NewRequest(http.MethodGet, "/api/v1/places/autocomplete?input=bar", nil))

	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want 502", rec.Code)
	}
	if redirected.Load() {
		t.Fatal("request followed provider redirect")
	}
}

func TestAutocompleteMissingAPIKeyReturnsServiceUnavailable(t *testing.T) {
	handler := NewHandler("", nil, nil)
	rec := httptest.NewRecorder()
	handler.Autocomplete(rec, httptest.NewRequest(http.MethodGet, "/api/v1/places/autocomplete?input=bar", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
}

func TestAutocompleteRateLimitsClient(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		io.WriteString(w, `{"suggestions":[]}`)
	}))
	defer server.Close()

	handler := NewHandler("key", server.Client(), nil)
	handler.endpoint = server.URL
	handler.limiter = newRequestLimiter(1, time.Minute)
	for i, wantStatus := range []int{http.StatusOK, http.StatusTooManyRequests} {
		rec := httptest.NewRecorder()
		handler.Autocomplete(rec, httptest.NewRequest(http.MethodGet, "/api/v1/places/autocomplete?input=bar", nil))
		if rec.Code != wantStatus {
			t.Errorf("request %d status = %d, want %d", i+1, rec.Code, wantStatus)
		}
	}
	if calls.Load() != 1 {
		t.Errorf("provider calls = %d, want 1", calls.Load())
	}
}

func TestAutocompleteForwardsRequestedLocale(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var got googleRequest
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Fatalf("decode provider request: %v", err)
		}
		if got.LanguageCode != "en-US" || len(got.IncludedRegionCodes) != 1 || got.IncludedRegionCodes[0] != "US" {
			t.Errorf("provider locale = %+v", got)
		}
		io.WriteString(w, `{"suggestions":[]}`)
	}))
	defer server.Close()

	handler := NewHandler("key", server.Client(), nil)
	handler.endpoint = server.URL
	rec := httptest.NewRecorder()
	handler.Autocomplete(rec, httptest.NewRequest(http.MethodGet,
		"/api/v1/places/autocomplete?input=bar&languageCode=en-US&regionCode=us", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body.String())
	}
}
