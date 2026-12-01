package usecase

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/model"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/repository"
	appErrors "github.com/trallerdsI/beer-evaluation-api/pkg/errors"
	"github.com/trallerdsI/beer-evaluation-api/pkg/uuid"
)

type BreweryUsecase interface {
	Create(context.Context, *model.Brewery) error
	List(context.Context, string, int, int) ([]model.Brewery, int, error)
	GetByID(context.Context, string) (model.Brewery, error)
	Update(context.Context, string, *model.Brewery) error
}

type breweryUsecase struct {
	repo repository.BreweryRepository
}

func NewBreweryUsecase(repo repository.BreweryRepository) BreweryUsecase {
	return &breweryUsecase{repo: repo}
}

func (u *breweryUsecase) Create(ctx context.Context, brewery *model.Brewery) error {
	if u.repo == nil {
		return appErrors.NewUnavailableError()
	}
	if brewery == nil {
		return appErrors.NewAppError(400, "brewery is required", nil)
	}
	brewery.Name = model.NormalizeName(brewery.Name)
	if err := brewery.Validate(); err != nil {
		return appErrors.NewAppError(400, "brewery name is required", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return appErrors.NewAppError(500, "failed to generate brewery id", err)
	}
	brewery.ID = id
	brewery.IsActive = true
	brewery.CreatedAt = time.Time{}
	brewery.UpdatedAt = time.Time{}
	if err := u.repo.Create(ctx, brewery); err != nil {
		if errors.Is(err, repository.ErrDuplicateName) {
			return appErrors.NewAppError(409, "brewery name already exists", err)
		}
		return appErrors.NewAppError(500, "failed to create brewery", err)
	}
	return nil
}

func (u *breweryUsecase) GetByID(ctx context.Context, id string) (model.Brewery, error) {
	if u.repo == nil {
		return model.Brewery{}, appErrors.NewUnavailableError()
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return model.Brewery{}, appErrors.NewAppError(400, "brewery id is required", nil)
	}
	brewery, err := u.repo.GetByID(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return model.Brewery{}, appErrors.NewAppError(404, "brewery not found", err)
	}
	if err != nil {
		return model.Brewery{}, appErrors.NewAppError(500, "failed to retrieve brewery", err)
	}
	return brewery, nil
}

func (u *breweryUsecase) List(ctx context.Context, search string, page, pageSize int) ([]model.Brewery, int, error) {
	if u.repo == nil {
		return nil, 0, appErrors.NewUnavailableError()
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 {
		pageSize = 10
	}
	if pageSize > 50 {
		pageSize = 50
	}
	offset := int(^uint(0) >> 1)
	if pagesBeforeCurrent := page - 1; pagesBeforeCurrent <= offset/pageSize {
		offset = pagesBeforeCurrent * pageSize
	}
	breweries, total, err := u.repo.List(ctx, strings.TrimSpace(search), pageSize, offset)
	if err != nil {
		return nil, 0, appErrors.NewAppError(500, "failed to list breweries", err)
	}
	return breweries, total, nil
}

func (u *breweryUsecase) Update(ctx context.Context, id string, brewery *model.Brewery) error {
	if u.repo == nil {
		return appErrors.NewUnavailableError()
	}
	if brewery == nil {
		return appErrors.NewAppError(400, "brewery is required", nil)
	}
	id = strings.TrimSpace(id)
	if id == "" {
		return appErrors.NewAppError(400, "brewery id is required", nil)
	}
	brewery.Name = model.NormalizeName(brewery.Name)
	if err := brewery.Validate(); err != nil {
		return appErrors.NewAppError(400, "brewery name is required", err)
	}
	brewery.ID = id
	if err := u.repo.Update(ctx, id, brewery); err != nil {
		switch {
		case errors.Is(err, repository.ErrDuplicateName):
			return appErrors.NewAppError(409, "brewery name already exists", err)
		case errors.Is(err, repository.ErrNotFound):
			return appErrors.NewAppError(404, "brewery not found", err)
		default:
			return appErrors.NewAppError(500, "failed to update brewery", err)
		}
	}
	return nil
}
