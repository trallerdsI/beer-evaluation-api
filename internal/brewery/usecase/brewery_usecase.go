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
	GetByID(context.Context, string) (model.Brewery, error)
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
