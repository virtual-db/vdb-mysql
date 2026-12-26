-- vdb-mysql oracle regression: changing Source rows of a table without a key after a client added a column
-- The row was read by one set of columns and changed by another, so the old Source row stayed visible.
-- seed: 7
-- mode: single
ALTER TABLE {p}_c ADD COLUMN z INT NOT NULL DEFAULT 7;
UPDATE {p}_c SET x = x + 10 WHERE x = 2;
SELECT x, y, z FROM {p}_c ORDER BY x, y, z;
DELETE FROM {p}_c WHERE x = 3;
SELECT x, y, z FROM {p}_c ORDER BY x, y, z;
SELECT COUNT(*) FROM {p}_c;
