-- vdb-mysql oracle regression: rows of a table without a usable key, read through an index after a delete or update
-- A nullable UNIQUE column is no usable key, so VDB knows a Source row by its whole content. Index lookups and
-- foreign-key checks returned rows that were deleted or changed through VDB (virtual-db/vdb-core#29).
-- seed: 1
-- mode: single
SELECT * FROM {p}_n WHERE u = 1;
DELETE FROM {p}_n WHERE u = 1;
SELECT * FROM {p}_n WHERE u = 1;
SELECT * FROM {p}_n WHERE u IN (1, 2, 4);
UPDATE {p}_n SET u = 1000 WHERE u = 2;
SELECT * FROM {p}_n WHERE u = 2;
SELECT * FROM {p}_n WHERE u = 1000;
DELETE FROM {p}_n WHERE m = 3 AND u IS NOT NULL;
SELECT * FROM {p}_n FORCE INDEX (m) WHERE m = 3;
DELETE FROM {p}_n WHERE u IS NULL AND m = 3 AND a_id IS NULL AND w = 'd3' LIMIT 1;
SELECT * FROM {p}_n FORCE INDEX (m) WHERE m = 3;
SELECT m, w FROM {p}_n FORCE INDEX (u) WHERE u IS NULL;
INSERT INTO {p}_n VALUES (1, 5, NULL, 'again');
SELECT * FROM {p}_n WHERE u = 1;
