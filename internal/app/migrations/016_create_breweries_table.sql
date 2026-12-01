CREATE TABLE IF NOT EXISTS breweries (
    id UUID PRIMARY KEY,
    name TEXT NOT NULL CHECK (length(btrim(name)) > 0),
    description TEXT,
    website TEXT,
    city TEXT,
    state TEXT,
    image_url TEXT,
    is_active BOOLEAN NOT NULL DEFAULT TRUE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE UNIQUE INDEX IF NOT EXISTS breweries_name_normalized_key
    ON breweries (LOWER(BTRIM(name)));

DROP TRIGGER IF EXISTS trg_breweries_updated_at ON breweries;
CREATE TRIGGER trg_breweries_updated_at
    BEFORE UPDATE ON breweries
    FOR EACH ROW EXECUTE FUNCTION set_updated_at();

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM information_schema.schemata WHERE schema_name = 'auth') THEN
        EXECUTE 'ALTER TABLE breweries ENABLE ROW LEVEL SECURITY';
        EXECUTE 'DROP POLICY IF EXISTS breweries_select ON breweries';
        EXECUTE 'CREATE POLICY breweries_select ON breweries FOR SELECT USING (true)';
        EXECUTE 'DROP POLICY IF EXISTS breweries_admin_insert ON breweries';
        EXECUTE $policy$
            CREATE POLICY breweries_admin_insert ON breweries
            FOR INSERT
            WITH CHECK (
                EXISTS (
                    SELECT 1 FROM beerUsers
                    WHERE beerUsers.id::text = auth.uid()::text
                      AND beerUsers.role = 'admin'
                )
            )
        $policy$;
        EXECUTE 'DROP POLICY IF EXISTS breweries_admin_update ON breweries';
        EXECUTE $policy$
            CREATE POLICY breweries_admin_update ON breweries
            FOR UPDATE
            USING (
                EXISTS (
                    SELECT 1 FROM beerUsers
                    WHERE beerUsers.id::text = auth.uid()::text
                      AND beerUsers.role = 'admin'
                )
            )
            WITH CHECK (
                EXISTS (
                    SELECT 1 FROM beerUsers
                    WHERE beerUsers.id::text = auth.uid()::text
                      AND beerUsers.role = 'admin'
                )
            )
        $policy$;
    END IF;
END $$;
