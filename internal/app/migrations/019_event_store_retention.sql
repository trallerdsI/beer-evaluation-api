-- Retain durable beer events for 90 days. Expired rows are pruned by the app.
CREATE INDEX IF NOT EXISTS idx_beer_events_timestamp
    ON beer_events (timestamp ASC);
