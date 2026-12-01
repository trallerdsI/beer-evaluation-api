package usecase

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/model"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/repository"
	appErrors "github.com/trallerdsI/beer-evaluation-api/pkg/errors"
)

type testBreweryRepository struct {
	createErr error
	created   *model.Brewery
	found     model.Brewery
	getErr    error
}

func (r *testBreweryRepository) Create(_ context.Context, brewery *model.Brewery) error {
	r.created = brewery
	return r.createErr
}

func (r *testBreweryRepository) GetByID(context.Context, string) (model.Brewery, error) {
	return r.found, r.getErr
}

func TestBreweryUsecaseCreateNormalizesNameAndGeneratesID(t *testing.T) {
	repo := &testBreweryRepository{}
	usecase := NewBreweryUsecase(repo)
	brewery := &model.Brewery{Name: "  Cervejaria Exemplo \n", ID: "client-id", IsActive: false}

	require.NoError(t, usecase.Create(context.Background(), brewery))
	require.Equal(t, "Cervejaria Exemplo", repo.created.Name)
	require.NotEqual(t, "client-id", repo.created.ID)
	require.NotEmpty(t, repo.created.ID)
	require.True(t, repo.created.IsActive)
}

func TestBreweryUsecaseCreateRejectsMissingName(t *testing.T) {
	repo := &testBreweryRepository{}
	err := NewBreweryUsecase(repo).Create(context.Background(), &model.Brewery{Name: " \t "})

	var appErr *appErrors.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 400, appErr.Code)
	require.Nil(t, repo.created)
}

func TestBreweryUsecaseCreateMapsDuplicateName(t *testing.T) {
	repo := &testBreweryRepository{createErr: repository.ErrDuplicateName}
	err := NewBreweryUsecase(repo).Create(context.Background(), &model.Brewery{Name: "Cervejaria Exemplo"})

	var appErr *appErrors.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 409, appErr.Code)
	require.True(t, errors.Is(err, repository.ErrDuplicateName))
}

func TestBreweryUsecaseGetByIDKeepsInactiveBreweryVisible(t *testing.T) {
	repo := &testBreweryRepository{found: model.Brewery{ID: "id-1", Name: "Cervejaria Inativa"}}
	brewery, err := NewBreweryUsecase(repo).GetByID(context.Background(), "id-1")

	require.NoError(t, err)
	require.False(t, brewery.IsActive)
}
