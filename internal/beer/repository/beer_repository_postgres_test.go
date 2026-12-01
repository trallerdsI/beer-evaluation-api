package repository

import (
	"context"
	"database/sql"
	stdErr "errors"
	"net/http"
	"testing"
	"time"

	"github.com/trallerdsI/beer-evaluation-api/internal/beer/model"
	"github.com/trallerdsI/beer-evaluation-api/pkg/errors"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestNewPostgresBeerRepository(t *testing.T) {
	tests := []struct {
		name    string
		db      *sql.DB
		wantErr bool
		errCode int
	}{
		{
			name:    "nil db returns unavailable error",
			db:      nil,
			wantErr: true,
			errCode: http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo, err := NewPostgresBeerRepository(tt.db)
			if (err != nil) != tt.wantErr {
				t.Fatalf("NewPostgresBeerRepository() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				var appErr *errors.AppError
				if !stdErr.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %T", err)
				}
				if appErr.Code != tt.errCode {
					t.Fatalf("error code = %d, want %d", appErr.Code, tt.errCode)
				}
				return
			}
			require.NotNil(t, repo)
		})
	}
}

func TestPostgresBeerRepository_Create(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name    string
		beer    *model.Beer
		setup   func(sqlmock.Sqlmock)
		wantErr bool
		errCode int
	}{
		{
			name: "success",
			beer: &model.Beer{ID: "1", Name: "IPA", CreatedBy: "u1", CreatedAt: time.Now().Format(time.RFC3339)},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("INSERT INTO beers").
					WithArgs("1", "IPA", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "u1", sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), nil).
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
			wantErr: false,
		},
		{
			name: "db exec error",
			beer: &model.Beer{ID: "2", Name: "IPA", CreatedBy: "u1", CreatedAt: time.Now().Format(time.RFC3339)},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("INSERT INTO beers").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
					WillReturnError(http.ErrHandlerTimeout)
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			err := repo.Create(context.Background(), tt.beer)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Create() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && tt.wantErr && tt.errCode > 0 {
				var appErr *errors.AppError
				if !stdErr.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %T", err)
				}
				if appErr.Code != tt.errCode {
					t.Fatalf("error code = %d, want %d", appErr.Code, tt.errCode)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPostgresBeerRepository_CreateMapsMissingBrewery(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}
	breweryID := "550e8400-e29b-41d4-a716-446655440000"
	mock.ExpectExec("INSERT INTO beers").
		WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg()).
		WillReturnError(&pq.Error{Code: "23503", Constraint: breweryForeignKey})

	err = repo.Create(context.Background(), &model.Beer{ID: "1", Name: "IPA", BreweryID: &breweryID})
	require.ErrorIs(t, err, ErrInvalidBreweryID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBeerRepository_GetByID(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name     string
		id       string
		setup    func(sqlmock.Sqlmock)
		wantErr  bool
		errCode  int
		wantName string
	}{
		{
			name:     "success",
			id:       "1",
			wantName: "IPA",
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("1").
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
			},
		},
		{
			name:    "not found",
			id:      "999",
			wantErr: true,
			errCode: http.StatusNotFound,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("999").
					WillReturnError(sql.ErrNoRows)
			},
		},
		{
			name:    "query error",
			id:      "1",
			wantErr: true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("1").
					WillReturnError(http.ErrHandlerTimeout)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			beer, err := repo.GetByID(context.Background(), tt.id)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetByID() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				if tt.errCode > 0 {
					var appErr *errors.AppError
					if !stdErr.As(err, &appErr) {
						t.Fatalf("expected *AppError, got %T", err)
					}
					if appErr.Code != tt.errCode {
						t.Fatalf("error code = %d, want %d", appErr.Code, tt.errCode)
					}
				}
				return
			}
			require.Equal(t, tt.wantName, beer.Name)
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPostgresBeerRepository_GetPaginated(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name      string
		page      int
		pageSize  int
		setup     func(sqlmock.Sqlmock)
		wantErr   bool
		wantBeers int
		wantTotal int
	}{
		{
			name:      "success",
			page:      1,
			pageSize:  10,
			wantBeers: 1,
			wantTotal: 1,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs(10, 0).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
				m.ExpectQuery("SELECT COUNT").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			},
		},
		{
			name:     "query error",
			page:     1,
			pageSize: 10,
			wantErr:  true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs(10, 0).
					WillReturnError(http.ErrHandlerTimeout)
			},
		},
		{
			name:      "success with null description/image_url",
			page:      1,
			pageSize:  10,
			wantBeers: 1,
			wantTotal: 1,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs(10, 0).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", nil, nil, 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
				m.ExpectQuery("SELECT COUNT").
					WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
			},
		},
		{
			name:     "count query error",
			page:     1,
			pageSize: 10,
			wantErr:  true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs(10, 0).
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
				m.ExpectQuery("SELECT COUNT").
					WillReturnError(http.ErrHandlerTimeout)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			beers, total, err := repo.GetPaginated(context.Background(), tt.page, tt.pageSize)
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetPaginated() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				require.Len(t, beers, tt.wantBeers)
				require.Equal(t, tt.wantTotal, total)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPostgresBeerRepository_GetAll(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name    string
		setup   func(sqlmock.Sqlmock)
		wantErr bool
		wantLen int
	}{
		{
			name:    "success",
			wantLen: 1,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
			},
		},
		{
			name:    "query error",
			wantErr: true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WillReturnError(http.ErrHandlerTimeout)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			beers, err := repo.GetAll(context.Background())
			if (err != nil) != tt.wantErr {
				t.Fatalf("GetAll() error = %v, wantErr %v", err, tt.wantErr)
			}
			if !tt.wantErr {
				require.Len(t, beers, tt.wantLen)
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPostgresBeerRepository_Update(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name    string
		id      string
		beer    model.Beer
		setup   func(sqlmock.Sqlmock)
		wantErr bool
		errCode int
	}{
		{
			name: "success",
			id:   "1",
			beer: model.Beer{Name: "IPA", Style: "Ale", Description: "desc", ImageUrl: "img.jpg", Alcohol: float64Ptr(5.5), Taste: "Doce", Aroma: "Floral", Color: "Clara", Body: "Leve", Carbonation: "Baixa", Finish: "Seco", CreatedBy: "u1", CreatedAt: time.Now().Format(time.RFC3339)},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("UPDATE beers").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "1").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name:    "exec error",
			id:      "1",
			beer:    model.Beer{Name: "IPA", CreatedBy: "u1", CreatedAt: time.Now().Format(time.RFC3339)},
			wantErr: true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("UPDATE beers").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "1").
					WillReturnError(http.ErrHandlerTimeout)
			},
		},
		{
			name:    "rows affected 0",
			id:      "999",
			beer:    model.Beer{Name: "IPA", CreatedBy: "u1", CreatedAt: time.Now().Format(time.RFC3339)},
			wantErr: true,
			errCode: http.StatusNotFound,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("UPDATE beers").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "999").
					WillReturnResult(sqlmock.NewResult(1, 0))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			err := repo.Update(context.Background(), tt.id, tt.beer)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Update() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errCode > 0 {
				var appErr *errors.AppError
				if !stdErr.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %T", err)
				}
				if appErr.Code != tt.errCode {
					t.Fatalf("error code = %d, want %d", appErr.Code, tt.errCode)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPostgresBeerRepository_Delete(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name    string
		id      string
		setup   func(sqlmock.Sqlmock)
		wantErr bool
		errCode int
	}{
		{
			name: "success",
			id:   "1",
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("DELETE FROM beers").
					WithArgs("1").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name:    "exec error",
			id:      "1",
			wantErr: true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("DELETE FROM beers").
					WithArgs("1").
					WillReturnError(http.ErrHandlerTimeout)
			},
		},
		{
			name:    "rows affected 0",
			id:      "999",
			wantErr: true,
			errCode: http.StatusNotFound,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec("DELETE FROM beers").
					WithArgs("999").
					WillReturnResult(sqlmock.NewResult(1, 0))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			err := repo.Delete(context.Background(), tt.id)
			if (err != nil) != tt.wantErr {
				t.Fatalf("Delete() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errCode > 0 {
				var appErr *errors.AppError
				if !stdErr.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %T", err)
				}
				if appErr.Code != tt.errCode {
					t.Fatalf("error code = %d, want %d", appErr.Code, tt.errCode)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPostgresBeerRepository_AddComment(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name    string
		id      string
		comment model.Comment
		setup   func(sqlmock.Sqlmock)
		wantErr bool
		errCode int
	}{
		{
			name:    "success",
			id:      "1",
			comment: model.Comment{ID: "c1", Text: "Great", Rating: 5},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("1").
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
				m.ExpectExec("UPDATE beers").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "1").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name:    "beer not found",
			id:      "999",
			comment: model.Comment{ID: "c1", Text: "Great", Rating: 5},
			wantErr: true,
			errCode: http.StatusNotFound,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("999").
					WillReturnError(sql.ErrNoRows)
			},
		},
		{
			name:    "update error after get",
			id:      "1",
			comment: model.Comment{ID: "c1", Text: "Great", Rating: 5},
			wantErr: true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("1").
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
				m.ExpectExec("UPDATE beers").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "1").
					WillReturnError(http.ErrHandlerTimeout)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			err := repo.AddComment(context.Background(), tt.id, tt.comment)
			if (err != nil) != tt.wantErr {
				t.Fatalf("AddComment() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errCode > 0 {
				var appErr *errors.AppError
				if !stdErr.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %T", err)
				}
				if appErr.Code != tt.errCode {
					t.Fatalf("error code = %d, want %d", appErr.Code, tt.errCode)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func TestPostgresBeerRepository_DeleteComment(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	tests := []struct {
		name      string
		beerID    string
		commentID string
		setup     func(sqlmock.Sqlmock)
		wantErr   bool
		errCode   int
	}{
		{
			name:      "success",
			beerID:    "1",
			commentID: "c1",
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("1").
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[{\"id\":\"c1\",\"text\":\"Great\",\"rating\":5}]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
				m.ExpectExec("UPDATE beers").
					WithArgs(sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), sqlmock.AnyArg(), "1").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
		},
		{
			name:      "beer not found",
			beerID:    "999",
			commentID: "c1",
			wantErr:   true,
			errCode:   http.StatusNotFound,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("999").
					WillReturnError(sql.ErrNoRows)
			},
		},
		{
			name:      "comment not found",
			beerID:    "1",
			commentID: "c2",
			wantErr:   true,
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectQuery("SELECT").
					WithArgs("1").
					WillReturnRows(sqlmock.NewRows([]string{"id", "name", "style", "description", "image_url", "alcohol", "taste", "aroma", "color", "body", "carbonation", "finish", "comments", "created_by", "created_at", "updated_at", "media", "purchase_location", "purchase_map_url", "brewery_id"}).
						AddRow("1", "IPA", "Ale", "desc", "img.jpg", 5.5, "Doce", "Floral", "Clara", "Leve", "Baixa", "Seco", []byte("[{\"id\":\"c1\",\"text\":\"Great\",\"rating\":5}]"), "u1", time.Now().Format(time.RFC3339), time.Now().Format(time.RFC3339), []byte("[]"), nil, nil, nil))
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tt.setup(mock)
			err := repo.DeleteComment(context.Background(), tt.beerID, tt.commentID)
			if (err != nil) != tt.wantErr {
				t.Fatalf("DeleteComment() error = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr && tt.errCode > 0 {
				var appErr *errors.AppError
				if !stdErr.As(err, &appErr) {
					t.Fatalf("expected *AppError, got %T", err)
				}
				if appErr.Code != tt.errCode {
					t.Fatalf("error code = %d, want %d", appErr.Code, tt.errCode)
				}
			}
			require.NoError(t, mock.ExpectationsWereMet())
		})
	}
}

func float64Ptr(v float64) *float64 {
	return &v
}

func TestPostgresBeerRepository_SearchBeers_CountError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	mock.ExpectQuery("SELECT COUNT").
		WillReturnError(http.ErrHandlerTimeout)

	_, _, _, err = repo.SearchBeers(context.Background(), model.BeerFilters{Query: "IPA", Page: 1, PageSize: 10})
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBeerRepository_SearchBeers_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	mock.ExpectQuery("SELECT COUNT").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT").
		WillReturnError(http.ErrHandlerTimeout)

	_, _, _, err = repo.SearchBeers(context.Background(), model.BeerFilters{Query: "IPA", Page: 1, PageSize: 10})
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBeerRepository_SearchBeers_FuzzyUsesTrigramColumn(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	mock.ExpectQuery("SELECT COUNT").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery("SELECT COUNT.*name_desc_trgm").
		WithArgs("ipaa", "Ale").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("name_desc_trgm").
		WithArgs("ipaa", "Ale", 10, 0).
		WillReturnError(http.ErrHandlerTimeout)

	_, _, _, err = repo.SearchBeers(context.Background(), model.BeerFilters{
		Query: "ipaa", Style: "Ale", Page: 1, PageSize: 10,
	})
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBeerRepository_SearchBeersFiltersByBreweryAndSortsByName(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}
	breweryID := "650e8400-e29b-41d4-a716-446655440000"
	mock.ExpectQuery(`SELECT COUNT.*brewery_id = \$2`).
		WithArgs("IPA", breweryID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery(`ORDER BY LOWER\(name\) ASC, id ASC`).
		WithArgs("IPA", breweryID, 10, 0).
		WillReturnError(http.ErrHandlerTimeout)

	_, _, _, err = repo.SearchBeers(context.Background(), model.BeerFilters{
		Query: "IPA", BreweryID: breweryID, SortBy: "name", Page: 1, PageSize: 10,
	})
	require.Error(t, err)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBeerRepository_SearchBeersFuzzyCountIncludesCombinedFilters(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}
	minAlcohol, maxAlcohol := 4.0, 6.0
	breweryID := "650e8400-e29b-41d4-a716-446655440000"
	mock.ExpectQuery("SELECT COUNT").
		WithArgs("IPAA", "IPA", minAlcohol, maxAlcohol, "Amargo", breweryID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(0))
	mock.ExpectQuery(`SELECT COUNT\(\*\).*brewery_id = \$6`).
		WithArgs("IPAA", "IPA", minAlcohol, maxAlcohol, "Amargo", breweryID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery(`ORDER BY created_at DESC, id ASC`).
		WithArgs("IPAA", "IPA", minAlcohol, maxAlcohol, "Amargo", breweryID, 10, 0).
		WillReturnRows(sqlmock.NewRows([]string{}))

	beers, total, fuzzy, err := repo.SearchBeers(context.Background(), model.BeerFilters{
		Query: "IPAA", Style: "IPA", MinAlcohol: &minAlcohol, MaxAlcohol: &maxAlcohol,
		Taste: "Amargo", BreweryID: breweryID, SortBy: "createdAt", Page: 1, PageSize: 10,
	})
	require.NoError(t, err)
	require.Empty(t, beers)
	require.Equal(t, 2, total)
	require.True(t, fuzzy)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBeerRepository_GetAdminStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	now := time.Now()

	mock.ExpectQuery("SELECT COUNT.*FROM beerUsers").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(10))
	mock.ExpectQuery("SELECT COUNT.*FROM beerUsers WHERE created").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("SELECT provider, COUNT").
		WillReturnRows(sqlmock.NewRows([]string{"provider", "count"}).AddRow("google", 5).AddRow("apple", 5))
	mock.ExpectQuery("SELECT COUNT.*FROM beerUsers WHERE role").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT COUNT.*FROM beers").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery("SELECT style, COUNT").
		WillReturnRows(sqlmock.NewRows([]string{"style", "cnt"}).AddRow("IPA", 2))
	mock.ExpectQuery("SELECT COUNT.*FROM beers WHERE created_at").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT COUNT.*FROM beers WHERE created_by").
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT COALESCE.*FROM beers").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(5))
	mock.ExpectQuery("SELECT").
		WillReturnRows(sqlmock.NewRows([]string{"positive", "negative"}).AddRow(3, 1))
	mock.ExpectQuery("SELECT COALESCE.*FROM beers").
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(4))
	mock.ExpectQuery("SELECT id, name").
		WillReturnRows(sqlmock.NewRows([]string{"id", "name", "cnt"}).AddRow("b1", "IPA", 2))
	mock.ExpectQuery("SELECT created_at").
		WillReturnRows(sqlmock.NewRows([]string{"created_at"}).AddRow(now))
	mock.ExpectQuery("SELECT GREATEST").
		WillReturnRows(sqlmock.NewRows([]string{"greatest"}).AddRow(now))

	stats, err := repo.GetAdminStats(context.Background())
	require.NoError(t, err)
	require.NotNil(t, stats)
	require.Equal(t, 10, stats.TotalUsers)
	require.Equal(t, 2, stats.NewUsersWeek)
	require.Equal(t, 1, stats.AdminsCount)
	require.Equal(t, 3, stats.TotalBeers)
	require.Len(t, stats.TopStyles, 1)
	require.Equal(t, "IPA", stats.TopStyles[0].Style)
	require.Equal(t, 1, stats.AddedLast30Days)
	require.Equal(t, 1, stats.UserCreatedBeers)
	require.Equal(t, 3, stats.Sentiment.Positive)
	require.Equal(t, 1, stats.Sentiment.Negative)
	require.Equal(t, 5, stats.TotalComments)
	require.Equal(t, 4, stats.TotalLikes)
	require.NotNil(t, stats.MostCommentedBeer)
	require.Equal(t, "b1", stats.MostCommentedBeer.ID)
	require.NoError(t, mock.ExpectationsWereMet())
}

func TestPostgresBeerRepository_GetUserStats(t *testing.T) {
	db, mock, err := sqlmock.New()
	require.NoError(t, err)
	defer db.Close()

	repo := &PostgresBeerRepository{db: db}

	userID := "user-1"

	mock.ExpectQuery("SELECT COUNT.*FROM beers.*jsonb_array_elements.*createdBy").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(3))
	mock.ExpectQuery("SELECT COALESCE.*SUM.*likes.*FROM beers.*jsonb_array_elements.*createdBy").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"coalesce"}).AddRow(10))
	mock.ExpectQuery("SELECT COUNT.*ANY.*likedBy").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(2))
	mock.ExpectQuery("SELECT COUNT.*createdBy.*positive.*boolean").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))
	mock.ExpectQuery("SELECT b.style, COUNT.*GROUP BY b.style").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"style", "cnt"}).AddRow("IPA", 2).AddRow("Stout", 1))
	mock.ExpectQuery("SELECT aroma.*FROM beers.*jsonb_array_elements.*createdBy").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"aroma"}).AddRow("Floral"))
	mock.ExpectQuery("SELECT COUNT.*FROM beers WHERE created_by").
		WithArgs(userID).
		WillReturnRows(sqlmock.NewRows([]string{"count"}).AddRow(1))

	stats, err := repo.GetUserStats(context.Background(), userID)
	require.NoError(t, err)
	require.NotNil(t, stats)
	require.Equal(t, userID, stats.UserID)
	require.Equal(t, 3, stats.TotalComments)
	require.Equal(t, 3, stats.BeersReviewed)
	require.Equal(t, 10, stats.LikesReceived)
	require.Equal(t, 2, stats.LikesGiven)
	require.InDelta(t, 33.33, stats.PositiveRatio, 0.01)
	require.Len(t, stats.FavoriteStyles, 2)
	require.Equal(t, "IPA", stats.FavoriteStyles[0].Style)
	require.Equal(t, "Floral", stats.TopAromaNotes)
	require.Equal(t, 1, stats.BeersAdded)
	require.NoError(t, mock.ExpectationsWereMet())
}
