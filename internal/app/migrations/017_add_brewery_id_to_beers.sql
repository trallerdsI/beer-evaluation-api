ALTER TABLE beers ADD COLUMN IF NOT EXISTS brewery_id UUID;

DO $$
BEGIN
    IF NOT EXISTS (
        SELECT 1
        FROM pg_constraint
        WHERE conname = 'beers_brewery_id_fkey'
          AND conrelid = 'beers'::regclass
    ) THEN
        ALTER TABLE beers
            ADD CONSTRAINT beers_brewery_id_fkey
            FOREIGN KEY (brewery_id)
            REFERENCES breweries(id)
            ON DELETE RESTRICT;
    END IF;
END $$;

CREATE INDEX IF NOT EXISTS idx_beers_brewery_id ON beers (brewery_id);
