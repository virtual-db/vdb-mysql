-- vdb-mysql oracle regression: a parent row whose keyless child rows were deleted or changed through VDB
-- The foreign-key check reads the child by column values. In a table without a usable key it still found the old
-- child rows and refused the DELETE (virtual-db/vdb-core#29). This seed's foreign keys are RESTRICT.
-- seed: 7
-- mode: single
DELETE FROM {p}_b WHERE a_id IN (380, 1112);
SELECT * FROM {p}_n WHERE a_id = 380;
DELETE FROM {p}_n WHERE a_id = 380;
SELECT * FROM {p}_n WHERE a_id = 380;
DELETE FROM {p}_a WHERE id = 380;
UPDATE {p}_n SET a_id = NULL WHERE a_id = 1112;
DELETE FROM {p}_a WHERE id = 1112;
DELETE FROM {p}_a WHERE id = 650;
