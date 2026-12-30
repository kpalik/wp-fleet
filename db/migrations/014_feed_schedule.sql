BEGIN IMMEDIATE;
ALTER TABLE wordfence ADD COLUMN interval_minutes INTEGER NOT NULL DEFAULT 0 CHECK(interval_minutes BETWEEN 0 AND 525600);
ALTER TABLE wordfence ADD COLUMN retry_at INTEGER NOT NULL DEFAULT 0;
ALTER TABLE wordfence ADD COLUMN strikes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE wordfence ADD COLUMN source TEXT NOT NULL DEFAULT 'operator' CHECK(source IN ('operator','scheduler'));
UPDATE wordfence SET next_check=0, retry_at=CASE WHEN result='http_429' THEN coalesce(checked_at,0)+3600 ELSE 0 END;
PRAGMA user_version=14;
COMMIT;
