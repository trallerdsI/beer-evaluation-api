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
