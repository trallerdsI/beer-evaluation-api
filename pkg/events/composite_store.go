package events

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/trallerdsI/beer-evaluation-api/pkg/metrics"
)

// CompositeStore tries a primary Store first, falling back to a secondary
// Store when the primary returns no events or an error. This prevents data
// loss when Redis keys expire (TTL) while ensuring PostgreSQL remains the
// source of truth.
type CompositeStore struct {
	primary  Publisher
	fallback interface {
		Store
		Publisher
	}
}

// NewCompositeStore creates a CompositeStore with the given stores.
// primary should be the fast cache (Redis); fallback should be durable (Postgres).
func NewCompositeStore(primary Publisher, fallback interface {
	Store
	Publisher
}) *CompositeStore {
	return &CompositeStore{primary: primary, fallback: fallback}
}

// ListSince returns events since a timestamp, trying primary first.
func (c *CompositeStore) ListSince(ctx context.Context, beerID string, since time.Time) ([]Event, error) {
	var durableErr error
	if c.fallback != nil {
		events, err := c.fallback.ListSince(ctx, beerID, since)
		if err == nil {
			return events, nil
		}
		durableErr = err
		recordStoreError(ctx, "postgres", "read", err)
	}
	if s, ok := c.primary.(Store); ok {
		events, err := s.ListSince(ctx, beerID, since)
		if err == nil {
			if durableErr != nil {
				metrics.EventStoreFallbacksTotal.WithLabelValues("read").Inc()
				slog.WarnContext(ctx, "serving cached events after durable store failure", "beer_id", beerID, "err", durableErr)
			}
			return events, nil
		}
		recordStoreError(ctx, "redis", "read", err)
		if durableErr != nil {
			return nil, errors.Join(durableErr, err)
		}
		return nil, err
	}
	if durableErr != nil {
		return nil, durableErr
	}
	return nil, errors.New("event store has no read backend")
}

// LatestEvent returns the most recent event metadata from the durable store,
// using the cache only when PostgreSQL is unavailable.
func (c *CompositeStore) LatestEvent(ctx context.Context, beerID string) (float64, string, error) {
	var durableErr error
	if c.fallback != nil {
		score, member, err := c.fallback.LatestEvent(ctx, beerID)
		if err == nil {
			return score, member, nil
		}
		durableErr = err
		recordStoreError(ctx, "postgres", "read_latest", err)
	}
	if s, ok := c.primary.(Store); ok {
		score, member, err := s.LatestEvent(ctx, beerID)
		if err == nil {
			if durableErr != nil {
				metrics.EventStoreFallbacksTotal.WithLabelValues("read_latest").Inc()
				slog.WarnContext(ctx, "serving cached latest event after durable store failure", "beer_id", beerID, "err", durableErr)
			}
			return score, member, nil
		}
		recordStoreError(ctx, "redis", "read_latest", err)
		if durableErr != nil {
			return 0, "", errors.Join(durableErr, err)
		}
		return 0, "", err
	}
	if durableErr != nil {
		return 0, "", durableErr
	}
	return 0, "", errors.New("event store has no read backend")
}

// Publish writes to PostgreSQL first, then refreshes the Redis cache.
func (c *CompositeStore) Publish(ctx context.Context, beerID string, ev Event) error {
	if c.fallback != nil {
		if err := c.fallback.Publish(ctx, beerID, ev); err != nil {
			recordStoreError(ctx, "postgres", "publish", err)
			return err
		}
		c.publishCache(ctx, beerID, ev)
		return nil
	}
	if c.primary != nil {
		if err := c.primary.Publish(ctx, beerID, ev); err != nil {
			recordStoreError(ctx, "redis", "publish", err)
			return err
		}
		return nil
	}
	return errors.New("event store has no write backend")
}

// PublishCache refreshes only the volatile primary store after an external
// transaction has already persisted the event durably.
func (c *CompositeStore) PublishCache(ctx context.Context, beerID string, ev Event) error {
	c.publishCache(ctx, beerID, ev)
	return nil
}

func (c *CompositeStore) publishCache(ctx context.Context, beerID string, ev Event) {
	if c.primary == nil {
		return
	}
	if err := c.primary.Publish(ctx, beerID, ev); err != nil {
		recordStoreError(ctx, "redis", "publish", err)
	}
}

func recordStoreError(ctx context.Context, backend, operation string, err error) {
	metrics.EventStoreErrorsTotal.WithLabelValues(backend, operation).Inc()
	slog.WarnContext(ctx, "event store operation failed", "backend", backend, "operation", operation, "err", err)
}
