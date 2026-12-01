package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"

	"github.com/lib/pq"
	"github.com/trallerdsI/beer-evaluation-api/internal/brewery/model"
	appErrors "github.com/trallerdsI/beer-evaluation-api/pkg/errors"
)

var (
	ErrDuplicateName = errors.New("brewery name already exists")
	ErrNotFound      = errors.New("brewery not found")
)

const nameUniqueConstraint = "breweries_name_normalized_key"

type BreweryRepository interface {
	Create(context.Context, *model.Brewery) error
	List(context.Context, string, int, int) ([]model.Brewery, int, error)
	GetByID(context.Context, string) (model.Brewery, error)
	Update(context.Context, string, *model.Brewery) error
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

type PostgresBreweryRepository struct {
	db querier
}

func NewPostgresBreweryRepository(db querier) (*PostgresBreweryRepository, error) {
	if db == nil || (reflect.ValueOf(db).Kind() == reflect.Ptr && reflect.ValueOf(db).IsNil()) {
		return nil, appErrors.NewUnavailableError()
	}
	if pinger, ok := db.(interface{ Ping() error }); ok {
		if err := pinger.Ping(); err != nil {
			return nil, appErrors.NewAppError(503, "brewery database unavailable", err)
		}
	}
	return &PostgresBreweryRepository{db: db}, nil
}

func (r *PostgresBreweryRepository) Create(ctx context.Context, brewery *model.Brewery) error {
	err := r.db.QueryRowContext(ctx, `
		INSERT INTO breweries (
			id, name, description, website, city, state, image_url, is_active
		) VALUES ($1, $2, $3, $4, $5, $6, $7, TRUE)
		RETURNING created_at, updated_at`,
		brewery.ID,
		brewery.Name,
		optionalString(brewery.Description),
		optionalString(brewery.Website),
		optionalString(brewery.City),
		optionalString(brewery.State),
		optionalString(brewery.ImageURL),
	).Scan(&brewery.CreatedAt, &brewery.UpdatedAt)
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.Constraint == nameUniqueConstraint {
			return fmt.Errorf("%w: %w", ErrDuplicateName, err)
		}
		return fmt.Errorf("create brewery: %w", err)
	}
	brewery.IsActive = true
	return nil
}

func (r *PostgresBreweryRepository) GetByID(ctx context.Context, id string) (model.Brewery, error) {
	brewery, err := scanBrewery(r.db.QueryRowContext(ctx, `
		SELECT id, name, description, website, city, state, image_url,
		       is_active, created_at, updated_at
		FROM breweries
		WHERE id = $1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return model.Brewery{}, ErrNotFound
	}
	if err != nil {
		return model.Brewery{}, fmt.Errorf("get brewery by id: %w", err)
	}
	return brewery, nil
}

func (r *PostgresBreweryRepository) List(ctx context.Context, search string, limit, offset int) ([]model.Brewery, int, error) {
	const searchCondition = `($1 = '' OR name ILIKE '%' || $1 || '%' OR
		COALESCE(description, '') ILIKE '%' || $1 || '%' OR
		COALESCE(city, '') ILIKE '%' || $1 || '%' OR
		COALESCE(state, '') ILIKE '%' || $1 || '%')`

	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM breweries WHERE `+searchCondition, search).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count breweries: %w", err)
	}

	rows, err := r.db.QueryContext(ctx, `
		SELECT id, name, description, website, city, state, image_url,
		       is_active, created_at, updated_at
		FROM breweries
		WHERE `+searchCondition+`
		ORDER BY LOWER(name), id
		LIMIT $2 OFFSET $3`, search, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("list breweries: %w", err)
	}
	defer rows.Close()

	breweries := make([]model.Brewery, 0)
	for rows.Next() {
		brewery, err := scanBrewery(rows)
		if err != nil {
			return nil, 0, fmt.Errorf("scan brewery: %w", err)
		}
		breweries = append(breweries, brewery)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, fmt.Errorf("iterate breweries: %w", err)
	}
	return breweries, total, nil
}

func (r *PostgresBreweryRepository) Update(ctx context.Context, id string, brewery *model.Brewery) error {
	err := r.db.QueryRowContext(ctx, `
		UPDATE breweries
		SET name = $1, description = $2, website = $3, city = $4, state = $5, image_url = $6
		WHERE id = $7
		RETURNING is_active, created_at, updated_at`,
		brewery.Name,
		optionalString(brewery.Description),
		optionalString(brewery.Website),
		optionalString(brewery.City),
		optionalString(brewery.State),
		optionalString(brewery.ImageURL),
		id,
	).Scan(&brewery.IsActive, &brewery.CreatedAt, &brewery.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		var pgErr *pq.Error
		if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.Constraint == nameUniqueConstraint {
			return fmt.Errorf("%w: %w", ErrDuplicateName, err)
		}
		return fmt.Errorf("update brewery: %w", err)
	}
	brewery.ID = id
	return nil
}

type rowScanner interface {
	Scan(...any) error
}

func scanBrewery(row rowScanner) (model.Brewery, error) {
	var brewery model.Brewery
	var description, website, city, state, imageURL sql.NullString
	err := row.Scan(
		&brewery.ID,
		&brewery.Name,
		&description,
		&website,
		&city,
		&state,
		&imageURL,
		&brewery.IsActive,
		&brewery.CreatedAt,
		&brewery.UpdatedAt,
	)
	if err != nil {
		return model.Brewery{}, err
	}
	brewery.Description = nullableString(description)
	brewery.Website = nullableString(website)
	brewery.City = nullableString(city)
	brewery.State = nullableString(state)
	brewery.ImageURL = nullableString(imageURL)
	return brewery, nil
}

func optionalString(value *string) any {
	if value == nil {
		return nil
	}
	return *value
}

func nullableString(value sql.NullString) *string {
	if !value.Valid {
		return nil
	}
	return &value.String
}
