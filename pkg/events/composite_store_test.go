package events

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fakeEventStore struct {
	publishErr   error
	listEvents   []Event
	listErr      error
	latestScore  float64
	latestMember string
	latestErr    error
}

func (s *fakeEventStore) Publish(context.Context, string, Event) error {
	return s.publishErr
}

func (s *fakeEventStore) ListSince(context.Context, string, time.Time) ([]Event, error) {
	return s.listEvents, s.listErr
}

func (s *fakeEventStore) LatestEvent(context.Context, string) (float64, string, error) {
	return s.latestScore, s.latestMember, s.latestErr
}

func TestCompositeStorePublishIgnoresCacheFailure(t *testing.T) {
	durable := &fakeEventStore{}
	cache := &fakeEventStore{publishErr: errors.New("redis unavailable")}

	if err := NewCompositeStore(cache, durable).Publish(context.Background(), "beer-1", Event{}); err != nil {
		t.Fatalf("expected durable publish to succeed despite cache failure, got %v", err)
	}
}

func TestCompositeStorePublishReturnsDurableFailure(t *testing.T) {
	durable := &fakeEventStore{publishErr: errors.New("postgres unavailable")}
	cache := &fakeEventStore{}

	if err := NewCompositeStore(cache, durable).Publish(context.Background(), "beer-1", Event{}); err == nil {
		t.Fatal("expected durable publish failure")
	}
}

func TestCompositeStoreReadsPostgresAsSourceOfTruth(t *testing.T) {
	durableEvent := Event{ID: "durable", BeerID: "beer-1", Type: TypeBeerCreated}
	durable := &fakeEventStore{listEvents: []Event{durableEvent}}
	cache := &fakeEventStore{listEvents: []Event{{ID: "cached"}}}

	got, err := NewCompositeStore(cache, durable).ListSince(context.Background(), "beer-1", time.Time{})
	if err != nil {
		t.Fatalf("ListSince returned error: %v", err)
	}
	if len(got) != 1 || got[0].ID != "durable" {
		t.Fatalf("got events %#v, expected durable event", got)
	}
}

func TestCompositeStoreFallsBackToCacheWhenPostgresFails(t *testing.T) {
	durable := &fakeEventStore{listErr: errors.New("postgres unavailable")}
	cachedEvent := Event{ID: "cached", BeerID: "beer-1", Type: TypeBeerUpdated}
	cache := &fakeEventStore{listEvents: []Event{cachedEvent}}

	got, err := NewCompositeStore(cache, durable).ListSince(context.Background(), "beer-1", time.Time{})
	if err != nil {
		t.Fatalf("ListSince returned error: %v", err)
	}
	if len(got) != 1 || got[0].ID != "cached" {
		t.Fatalf("got events %#v, expected cached fallback", got)
	}
}

func TestCompositeStoreReturnsErrorWhenBothReadsFail(t *testing.T) {
	durable := &fakeEventStore{listErr: errors.New("postgres unavailable")}
	cache := &fakeEventStore{listErr: errors.New("redis unavailable")}

	if _, err := NewCompositeStore(cache, durable).ListSince(context.Background(), "beer-1", time.Time{}); err == nil {
		t.Fatal("expected combined read failure")
	}
}
