ALTER TABLE beer_reports
    ALTER COLUMN user_id DROP NOT NULL;

ALTER TABLE beer_reports
    DROP CONSTRAINT IF EXISTS beer_reports_user_id_fkey;
ALTER TABLE beer_reports
    ADD CONSTRAINT beer_reports_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES beerUsers(id) ON DELETE SET NULL;

ALTER TABLE beer_reports
    DROP CONSTRAINT IF EXISTS beer_reports_resolved_by_fkey;
ALTER TABLE beer_reports
    ADD CONSTRAINT beer_reports_resolved_by_fkey
    FOREIGN KEY (resolved_by) REFERENCES beerUsers(id) ON DELETE SET NULL;

ALTER TABLE beer_deletion_requests
    ALTER COLUMN user_id DROP NOT NULL;

ALTER TABLE beer_deletion_requests
    DROP CONSTRAINT IF EXISTS beer_deletion_requests_user_id_fkey;
ALTER TABLE beer_deletion_requests
    ADD CONSTRAINT beer_deletion_requests_user_id_fkey
    FOREIGN KEY (user_id) REFERENCES beerUsers(id) ON DELETE SET NULL;

ALTER TABLE beer_deletion_requests
    DROP CONSTRAINT IF EXISTS beer_deletion_requests_reviewed_by_fkey;
ALTER TABLE beer_deletion_requests
    ADD CONSTRAINT beer_deletion_requests_reviewed_by_fkey
    FOREIGN KEY (reviewed_by) REFERENCES beerUsers(id) ON DELETE SET NULL;
