-- vdb-mysql oracle regression: a row whose foreign-key parent is itself or an earlier row of the same INSERT
-- InnoDB checks a self-referencing table row by row: a row may be its own parent, and a later row of one statement
-- may name an earlier one. A row naming a later one is refused.
-- seed: 7
-- mode: source
-- The table is made on the Source: the ALTER of _s is there to wait until VDB shows both.
-- source: CREATE TABLE {p}_t (id INT NOT NULL PRIMARY KEY, up INT NULL, KEY up (up), FOREIGN KEY (up) REFERENCES {p}_t (id)) ENGINE=InnoDB;
-- source: ALTER TABLE {p}_s ADD COLUMN z1 INT NOT NULL DEFAULT 4;
INSERT INTO {p}_t VALUES (1, 1);
INSERT INTO {p}_t VALUES (2, NULL), (3, 2), (4, 3);
INSERT INTO {p}_t VALUES (5, 6), (6, NULL);
INSERT INTO {p}_t VALUES (7, 7), (8, 7);
INSERT INTO {p}_t VALUES (9, 10);
SELECT id, up FROM {p}_t ORDER BY id;
