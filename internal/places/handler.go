package places

import (
	"bytes"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	apierrors "github.com/trallerdsI/beer-evaluation-api/pkg/errors"
	"github.com/trallerdsI/beer-evaluation-api/pkg/response"
)

const (
	autocompleteURL = "https://places.googleapis.com/v1/places:autocomplete"
	maxInputLength  = 200
	maxSuggestions  = 5
)

type Suggestion struct {
	PlaceID string `json:"placeId"`
	Name    string `json:"name"`
	Address string `json:"address"`
	MapURL  string `json:"mapUrl"`
}

type autocompleteResponse struct {
	Suggestions []Suggestion `json:"suggestions"`
}

type googleRequest struct {
	Input               string   `json:"input"`
	SessionToken        string   `json:"sessionToken,omitempty"`
	LanguageCode        string   `json:"languageCode"`
	IncludedRegionCodes []string `json:"includedRegionCodes"`
	MaxResultCount      int      `json:"maxResultCount"`
}

type googleResponse struct {
	Suggestions []struct {
		PlacePrediction struct {
			PlaceID string `json:"placeId"`
			Text    struct {
				Text string `json:"text"`
			} `json:"text"`
			StructuredFormat struct {
				MainText struct {
					Text string `json:"text"`
				} `json:"mainText"`
				SecondaryText struct {
					Text string `json:"text"`
				} `json:"secondaryText"`
			} `json:"structuredFormat"`
		} `json:"placePrediction"`
	} `json:"suggestions"`
}

type Handler struct {
	apiKey   string
	client   *http.Client
	logger   *slog.Logger
	endpoint string
	limiter  *requestLimiter
}

func NewHandler(apiKey string, client *http.Client, logger *slog.Logger) *Handler {
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	safeClient := *client
	safeClient.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &Handler{
		apiKey:   strings.TrimSpace(apiKey),
		client:   &safeClient,
		logger:   logger,
		endpoint: autocompleteURL,
		limiter:  newRequestLimiter(60, time.Minute),
	}
}

func (h *Handler) Autocomplete(w http.ResponseWriter, r *http.Request) {
	input := strings.TrimSpace(r.URL.Query().Get("input"))
	inputLength := utf8.RuneCountInString(input)
	if inputLength < 3 || inputLength > maxInputLength {
		response.SendProblem(w, apierrors.NewProblem(
			http.StatusBadRequest,
			"invalid_input",
			"O termo de busca deve conter entre 3 e 200 caracteres.",
		))
		return
	}

	sessionToken := strings.TrimSpace(r.URL.Query().Get("sessionToken"))
	if len(sessionToken) > 128 {
		response.SendProblem(w, apierrors.NewProblem(
			http.StatusBadRequest,
			"invalid_session_token",
			"O token da sessão é inválido.",
		))
		return
	}

	language := r.URL.Query().Get("languageCode")
	if language == "" {
		language = "pt-BR"
	}
	region := r.URL.Query().Get("regionCode")
	if region == "" {
		region = "BR"
	}
	if !validLanguageCode(language) || !validRegionCode(region) {
		response.SendProblem(w, apierrors.NewProblem(
			http.StatusBadRequest,
			"invalid_locale",
			"O idioma ou a região informados são inválidos.",
		))
		return
	}

	if !h.limiter.allow(requestClientIP(r)) {
		w.Header().Set("Retry-After", "60")
		response.SendProblem(w, apierrors.NewProblem(
			http.StatusTooManyRequests,
			"rate_limit_exceeded",
			"Muitas buscas de locais. Tente novamente dentro de 60 segundos.",
		))
		return
	}

	if h.apiKey == "" {
		response.SendProblem(w, apierrors.NewProblem(
			http.StatusServiceUnavailable,
			"places_not_configured",
			"A busca de locais está temporariamente indisponível.",
		))
		return
	}

	payload, err := json.Marshal(googleRequest{
		Input:               input,
		SessionToken:        sessionToken,
		LanguageCode:        language,
		IncludedRegionCodes: []string{strings.ToUpper(region)},
		MaxResultCount:      maxSuggestions,
	})
	if err != nil {
		h.writeProviderError(w, r, "failed to encode request")
		return
	}

	req, err := http.NewRequestWithContext(r.Context(), http.MethodPost, h.endpoint, bytes.NewReader(payload))
	if err != nil {
		h.writeProviderError(w, r, "failed to create request")
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Goog-Api-Key", h.apiKey)
	req.Header.Set("X-Goog-FieldMask", "suggestions.placePrediction.placeId,suggestions.placePrediction.text.text,suggestions.placePrediction.structuredFormat")

	res, err := h.client.Do(req)
	if err != nil {
		h.writeProviderError(w, r, "request failed")
		return
	}
	defer res.Body.Close()
	if res.StatusCode < http.StatusOK || res.StatusCode >= http.StatusMultipleChoices {
		h.writeProviderError(w, r, fmt.Sprintf("provider returned status %d", res.StatusCode))
		return
	}

	var googleResult googleResponse
	if err := json.NewDecoder(res.Body).Decode(&googleResult); err != nil {
		h.writeProviderError(w, r, "invalid provider response")
		return
	}

	result := autocompleteResponse{Suggestions: make([]Suggestion, 0, len(googleResult.Suggestions))}
	for _, suggestion := range googleResult.Suggestions {
		prediction := suggestion.PlacePrediction
		if prediction.PlaceID == "" {
			continue
		}
		name := prediction.StructuredFormat.MainText.Text
		address := prediction.StructuredFormat.SecondaryText.Text
		if name == "" {
			name = prediction.Text.Text
		}
		if address == "" && name != prediction.Text.Text {
			address = prediction.Text.Text
		}
		if name == "" {
			continue
		}
		mapQuery := strings.TrimSpace(strings.Join([]string{name, address}, " "))
		mapURL := "https://www.google.com/maps/search/?" + url.Values{
			"api":            {"1"},
			"query":          {mapQuery},
			"query_place_id": {prediction.PlaceID},
		}.Encode()
		result.Suggestions = append(result.Suggestions, Suggestion{
			PlaceID: prediction.PlaceID,
			Name:    name,
			Address: address,
			MapURL:  mapURL,
		})
	}
	response.SendResponse(w, http.StatusOK, result)
}

func (h *Handler) writeProviderError(w http.ResponseWriter, r *http.Request, reason string) {
	h.logger.ErrorContext(r.Context(), "Google Places autocomplete unavailable", "reason", reason)
	response.SendProblem(w, apierrors.NewProblem(
		http.StatusBadGateway,
		"places_provider_unavailable",
		"Não foi possível consultar sugestões de locais agora.",
	))
}

func validLanguageCode(value string) bool {
	if value == "" || len(value) > 35 {
		return false
	}
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-') {
			return false
		}
	}
	return true
}

func validRegionCode(value string) bool {
	if len(value) != 2 {
		return false
	}
	for _, r := range value {
		if !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')) {
			return false
		}
	}
	return true
}

type requestLimiter struct {
	mu      sync.Mutex
	hits    map[string][]time.Time
	limit   int
	window  time.Duration
	cleaned time.Time
}

func newRequestLimiter(limit int, window time.Duration) *requestLimiter {
	return &requestLimiter{
		hits:    make(map[string][]time.Time),
		limit:   limit,
		window:  window,
		cleaned: time.Now(),
	}
}

func (l *requestLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	cutoff := now.Add(-l.window)
	if now.Sub(l.cleaned) >= l.window {
		for client, hits := range l.hits {
			if len(hits) == 0 || !hits[len(hits)-1].After(cutoff) {
				delete(l.hits, client)
			}
		}
		l.cleaned = now
	}
	if len(l.hits) >= 10000 {
		for client, hits := range l.hits {
			if len(hits) == 0 || !hits[len(hits)-1].After(cutoff) {
				delete(l.hits, client)
			}
		}
		if len(l.hits) >= 10000 {
			return false
		}
	}

	hits := l.hits[key]
	firstValid := 0
	for firstValid < len(hits) && !hits[firstValid].After(cutoff) {
		firstValid++
	}
	hits = hits[firstValid:]
	if len(hits) >= l.limit {
		l.hits[key] = hits
		return false
	}
	l.hits[key] = append(hits, now)
	return true
}

func requestClientIP(r *http.Request) string {
	if strings.EqualFold(os.Getenv("TRUST_PROXY"), "true") {
		if forwarded := strings.Split(r.Header.Get("X-Forwarded-For"), ","); len(forwarded) > 0 && strings.TrimSpace(forwarded[0]) != "" {
			return strings.TrimSpace(forwarded[0])
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
