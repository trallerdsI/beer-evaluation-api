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
	listed    []model.Brewery
	listTotal int
	listErr   error
	search    string
	limit     int
	offset    int
	updated   *model.Brewery
	updateID  string
	updateErr error
}

func (r *testBreweryRepository) Create(_ context.Context, brewery *model.Brewery) error {
	r.created = brewery
	return r.createErr
}

func (r *testBreweryRepository) GetByID(context.Context, string) (model.Brewery, error) {
	return r.found, r.getErr
}

func (r *testBreweryRepository) List(_ context.Context, search string, limit, offset int) ([]model.Brewery, int, error) {
	r.search, r.limit, r.offset = search, limit, offset
	return r.listed, r.listTotal, r.listErr
}

func (r *testBreweryRepository) Update(_ context.Context, id string, brewery *model.Brewery) error {
	r.updateID, r.updated = id, brewery
	return r.updateErr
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

func TestBreweryUsecaseListTrimsSearchAndClampsPagination(t *testing.T) {
	repo := &testBreweryRepository{listed: []model.Brewery{{ID: "id-1", Name: "Brewery"}}, listTotal: 1}
	breweries, total, err := NewBreweryUsecase(repo).List(context.Background(), "  ipa  ", 2, 100)

	require.NoError(t, err)
	require.Equal(t, repo.listed, breweries)
	require.Equal(t, 1, total)
	require.Equal(t, "ipa", repo.search)
	require.Equal(t, 50, repo.limit)
	require.Equal(t, 50, repo.offset)

	maxInt := int(^uint(0) >> 1)
	_, _, err = NewBreweryUsecase(repo).List(context.Background(), "", maxInt, 50)
	require.NoError(t, err)
	require.Equal(t, maxInt, repo.offset)
}

func TestBreweryUsecaseUpdateNormalizesNameAndMapsErrors(t *testing.T) {
	repo := &testBreweryRepository{}
	brewery := &model.Brewery{Name: "  Updated Brewery  "}
	require.NoError(t, NewBreweryUsecase(repo).Update(context.Background(), " id-1 ", brewery))
	require.Equal(t, "Updated Brewery", repo.updated.Name)
	require.Equal(t, "id-1", repo.updated.ID)
	require.Equal(t, "id-1", repo.updateID)

	repo.updateErr = repository.ErrNotFound
	err := NewBreweryUsecase(repo).Update(context.Background(), "id-2", &model.Brewery{Name: "Brewery"})
	var appErr *appErrors.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 404, appErr.Code)

	repo.updateErr = repository.ErrDuplicateName
	err = NewBreweryUsecase(repo).Update(context.Background(), "id-2", &model.Brewery{Name: "Brewery"})
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, 409, appErr.Code)
}
