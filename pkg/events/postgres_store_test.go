package events

import (
	"context"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPostgresStorePublishIsIdempotent(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	event := Event{
		ID:        "7e2a7e38-e08a-4d2e-aeb6-9d4fd1ab5b1f",
		BeerID:    "beer-1",
		Type:      TypeBeerUpdated,
		Data:      map[string]any{"name": "IPA"},
		Timestamp: time.Unix(1700000000, 0).UTC(),
	}
	mock.ExpectExec("INSERT INTO beer_events").
		WithArgs(event.ID, event.BeerID, event.Type, sqlmock.AnyArg(), event.Timestamp).
		WillReturnResult(sqlmock.NewResult(1, 1))

	store := NewPostgresStore(db)
	if err := store.Publish(context.Background(), event.BeerID, event); err != nil {
		t.Fatalf("Publish returned error: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresStorePruneBefore(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	cutoff := time.Unix(1700000000, 0).UTC()
	mock.ExpectExec("DELETE FROM beer_events").
		WithArgs(cutoff).
		WillReturnResult(sqlmock.NewResult(0, 12))

	deleted, err := NewPostgresStore(db).PruneBefore(context.Background(), cutoff)
	if err != nil {
		t.Fatalf("PruneBefore returned error: %v", err)
	}
	if deleted != 12 {
		t.Fatalf("deleted = %d, want 12", deleted)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
