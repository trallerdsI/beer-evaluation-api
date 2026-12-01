package repository

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/model"
)

func TestPostgresBreweryRepositoryCreate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo, err := NewPostgresBreweryRepository(db)
	require.NoError(t, err)
	now := time.Now()
	name := "Cervejaria Exemplo"
	brewery := &model.Brewery{ID: "id-1", Name: name}
	mock.ExpectQuery("INSERT INTO breweries").
		WithArgs("id-1", name, nil, nil, nil, nil, nil).
		WillReturnRows(sqlmock.NewRows([]string{"created_at", "updated_at"}).AddRow(now, now))

	require.NoError(t, repo.Create(context.Background(), brewery))
	require.True(t, brewery.IsActive)
	require.Equal(t, now, brewery.CreatedAt)
	require.Equal(t, now, brewery.UpdatedAt)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBreweryRepositoryCreateMapsDuplicateName(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo, err := NewPostgresBreweryRepository(db)
	require.NoError(t, err)
	mock.ExpectQuery("INSERT INTO breweries").
		WithArgs("id-1", "Cervejaria Exemplo", nil, nil, nil, nil, nil).
		WillReturnError(&pq.Error{Code: "23505", Constraint: nameUniqueConstraint})

	err = repo.Create(context.Background(), &model.Brewery{ID: "id-1", Name: "Cervejaria Exemplo"})
	require.ErrorIs(t, err, ErrDuplicateName)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBreweryRepositoryGetByID(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo, err := NewPostgresBreweryRepository(db)
	require.NoError(t, err)
	now := time.Now()
	mock.ExpectQuery("SELECT id, name").
		WithArgs("id-1").
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "description", "website", "city", "state", "image_url",
			"is_active", "created_at", "updated_at",
		}).AddRow("id-1", "Cervejaria Exemplo", nil, nil, "Porto Alegre", nil, nil, false, now, now))

	brewery, err := repo.GetByID(context.Background(), "id-1")
	require.NoError(t, err)
	require.Equal(t, "Cervejaria Exemplo", brewery.Name)
	require.False(t, brewery.IsActive)
	require.Nil(t, brewery.Description)
	require.Nil(t, brewery.Website)
	require.Equal(t, "Porto Alegre", *brewery.City)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBreweryRepositoryGetByIDNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo, err := NewPostgresBreweryRepository(db)
	require.NoError(t, err)
	mock.ExpectQuery("SELECT id, name").WithArgs("missing").WillReturnError(sql.ErrNoRows)

	_, err = repo.GetByID(context.Background(), "missing")
	require.True(t, errors.Is(err, ErrNotFound))
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBreweryRepositoryList(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo, err := NewPostgresBreweryRepository(db)
	require.NoError(t, err)
	now := time.Now()
	mock.ExpectQuery("SELECT COUNT\\(\\*\\) FROM breweries").
		WithArgs("ipa").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT id, name").
		WithArgs("ipa", 10, 0).
		WillReturnRows(sqlmock.NewRows([]string{
			"id", "name", "description", "website", "city", "state", "image_url",
			"is_active", "created_at", "updated_at",
		}).AddRow("id-1", "IPA Brewery", "Description", "https://example.com", "Porto Alegre", "RS", nil, true, now, now))

	breweries, total, err := repo.List(context.Background(), "ipa", 10, 0)
	require.NoError(t, err)
	require.Equal(t, 1, total)
	require.Len(t, breweries, 1)
	require.Equal(t, "IPA Brewery", breweries[0].Name)
	require.Equal(t, "Porto Alegre", *breweries[0].City)
	require.True(t, breweries[0].IsActive)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBreweryRepositoryUpdate(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo, err := NewPostgresBreweryRepository(db)
	require.NoError(t, err)
	now := time.Now()
	description := "New description"
	brewery := &model.Brewery{Name: "Updated Brewery", Description: &description}
	mock.ExpectQuery("UPDATE breweries").
		WithArgs("Updated Brewery", description, nil, nil, nil, nil, "id-1").
		WillReturnRows(sqlmock.NewRows([]string{"is_active", "created_at", "updated_at"}).AddRow(false, now, now))

	require.NoError(t, repo.Update(context.Background(), "id-1", brewery))
	require.Equal(t, "id-1", brewery.ID)
	require.False(t, brewery.IsActive)
	require.Equal(t, now, brewery.UpdatedAt)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBreweryRepositoryUpdateMapsNotFoundAndDuplicateName(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo, err := NewPostgresBreweryRepository(db)
	require.NoError(t, err)
	brewery := &model.Brewery{Name: "Brewery"}
	mock.ExpectQuery("UPDATE breweries").
		WithArgs("Brewery", nil, nil, nil, nil, nil, "missing").
		WillReturnError(sql.ErrNoRows)
	require.ErrorIs(t, repo.Update(context.Background(), "missing", brewery), ErrNotFound)

	mock.ExpectQuery("UPDATE breweries").
		WithArgs("Brewery", nil, nil, nil, nil, nil, "id-2").
		WillReturnError(&pq.Error{Code: "23505", Constraint: nameUniqueConstraint})
	require.ErrorIs(t, repo.Update(context.Background(), "id-2", brewery), ErrDuplicateName)
	require.NoError(t, mock.ExpectationsWereMet())
}
