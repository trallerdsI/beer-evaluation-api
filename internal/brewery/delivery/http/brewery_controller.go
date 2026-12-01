package http

import (
	"encoding/json"
	stderrors "errors"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-playground/validator/v10"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/model"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/usecase"
	appErrors "github.com/trallerdsI/beer-evaluation-api/pkg/errors"
	"github.com/trallerdsI/beer-evaluation-api/pkg/middleware"
	"github.com/trallerdsI/beer-evaluation-api/pkg/response"
	"github.com/trallerdsI/beer-evaluation-api/pkg/validation"
)

const (
	defaultPageSize = 10
	maxPageSize     = 50
)

type BreweryController struct {
	usecase   usecase.BreweryUsecase
	logger    *slog.Logger
	validator *validator.Validate
}

type breweryInput struct {
	Name        string  `json:"name" validate:"required,min=1,max=200"`
	Description *string `json:"description" validate:"omitempty,max=2000"`
	Website     *string `json:"website" validate:"omitempty,url,max=2048"`
	City        *string `json:"city" validate:"omitempty,max=100"`
	State       *string `json:"state" validate:"omitempty,max=100"`
	ImageURL    *string `json:"imageUrl" validate:"omitempty,url,max=2048"`
}

type brewerySearchInput struct {
	Query string `validate:"max=100"`
}

func (input breweryInput) model() model.Brewery {
	return model.Brewery{
		Name:        input.Name,
		Description: input.Description,
		Website:     input.Website,
		City:        input.City,
		State:       input.State,
		ImageURL:    input.ImageURL,
	}
}

func NewBreweryController(u usecase.BreweryUsecase, logger *slog.Logger) *BreweryController {
	if logger == nil {
		logger = slog.Default()
	}
	return &BreweryController{usecase: u, logger: logger, validator: validator.New()}
}

func (c *BreweryController) List(w http.ResponseWriter, r *http.Request) {
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if err := c.validator.Struct(brewerySearchInput{Query: query}); err != nil {
		c.sendValidationError(w, r, err)
		return
	}

	page := intParam(r.URL.Query().Get("page"), 1)
	pageSize := intParam(r.URL.Query().Get("pageSize"), defaultPageSize)
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 1
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	breweries, total, err := c.usecase.List(r.Context(), query, page, pageSize)
	if err != nil {
		c.writeError(w, r, err, "Failed to list breweries", http.StatusInternalServerError)
		return
	}
	if breweries == nil {
		breweries = []model.Brewery{}
	}
	response.SendResponse(w, http.StatusOK, map[string]any{
		"breweries": breweries,
		"total":     total,
		"page":      page,
		"pageSize":  pageSize,
	})
}

func (c *BreweryController) GetByID(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := c.validator.Var(id, "required,uuid"); err != nil {
		c.sendValidationError(w, r, err)
		return
	}

	brewery, err := c.usecase.GetByID(r.Context(), id)
	if err != nil {
		c.writeError(w, r, err, "Failed to retrieve brewery", http.StatusInternalServerError)
		return
	}
	response.SendResponse(w, http.StatusOK, brewery)
}

func (c *BreweryController) Create(w http.ResponseWriter, r *http.Request) {
	input, ok := c.decodeInput(w, r)
	if !ok {
		return
	}
	brewery := input.model()
	if err := c.usecase.Create(r.Context(), &brewery); err != nil {
		c.writeError(w, r, err, "Failed to create brewery", http.StatusInternalServerError)
		return
	}
	response.SendResponse(w, http.StatusCreated, brewery)
}

func (c *BreweryController) Update(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("id"))
	if err := c.validator.Var(id, "required,uuid"); err != nil {
		c.sendValidationError(w, r, err)
		return
	}
	input, ok := c.decodeInput(w, r)
	if !ok {
		return
	}
	brewery := input.model()
	if err := c.usecase.Update(r.Context(), id, &brewery); err != nil {
		c.writeError(w, r, err, "Failed to update brewery", http.StatusInternalServerError)
		return
	}
	response.SendResponse(w, http.StatusOK, brewery)
}

func (c *BreweryController) decodeInput(w http.ResponseWriter, r *http.Request) (breweryInput, bool) {
	if r.Body == nil {
		c.sendProblem(w, r, appErrors.NewProblem(http.StatusBadRequest, "invalid_request_body", "The request body is required."))
		return breweryInput{}, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)

	var input breweryInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		c.sendProblem(w, r, appErrors.NewProblem(http.StatusBadRequest, "invalid_request_body", "The request body is invalid."))
		return breweryInput{}, false
	}
	if err := c.validator.Struct(input); err != nil {
		c.sendValidationError(w, r, err)
		return breweryInput{}, false
	}
	return input, true
}

func (c *BreweryController) sendValidationError(w http.ResponseWriter, r *http.Request, err error) {
	problem := appErrors.NewProblem(http.StatusBadRequest, "validation_failed", "The brewery request contains invalid values.")
	var validationErrors validator.ValidationErrors
	if stderrors.As(err, &validationErrors) {
		problem.Details = make([]appErrors.ProblemDetail, 0, len(validationErrors))
		for _, fieldError := range validationErrors {
			problem.Details = append(problem.Details, appErrors.ProblemDetail{
				Field:  validation.FieldLabel(fieldError.Field()),
				Code:   "invalid_" + fieldError.Tag(),
				Detail: validation.FieldLabel(fieldError.Field()) + ": " + validation.RuleMessage(fieldError),
			})
		}
	}
	c.sendProblem(w, r, problem)
}

func (c *BreweryController) writeError(w http.ResponseWriter, r *http.Request, err error, detail string, status int) {
	c.logger.ErrorContext(r.Context(), detail, "err", err)
	var appErr *appErrors.AppError
	if stderrors.As(err, &appErr) {
		c.sendProblem(w, r, appErr.ToProblem(r.URL.Path))
		return
	}
	c.sendProblem(w, r, appErrors.NewProblem(status, appErrors.HTTPStatusSlug(status), detail))
}

func (c *BreweryController) sendProblem(w http.ResponseWriter, r *http.Request, problem *appErrors.Problem) {
	if traceID := middleware.TraceIDFromContext(r.Context()); traceID != "" {
		problem.TraceID = traceID
	}
	response.SendProblem(w, problem)
}

func intParam(value string, fallback int) int {
	if value == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return fallback
	}
	return parsed
}
