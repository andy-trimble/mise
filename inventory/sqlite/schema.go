package sqlite

import (
	"database/sql"
	"fmt"
)

// migrations[i] moves the schema from user_version i to i+1.
var migrations = []string{
	`CREATE TABLE items (
		name    TEXT PRIMARY KEY,
		kind    TEXT NOT NULL,
		unit    TEXT NOT NULL DEFAULT '',
		on_hand REAL NOT NULL DEFAULT 0,
		minimum REAL,
		seq     INTEGER NOT NULL
	);
	CREATE TABLE batch_defs (
		product TEXT PRIMARY KEY REFERENCES items(name),
		yield   REAL NOT NULL
	);
	CREATE TABLE batch_inputs (
		product TEXT NOT NULL REFERENCES batch_defs(product) ON DELETE CASCADE,
		seq     INTEGER NOT NULL,
		item    TEXT NOT NULL REFERENCES items(name),
		amount  REAL NOT NULL,
		PRIMARY KEY (product, seq)
	);
	CREATE TABLE recipes (name TEXT PRIMARY KEY);
	CREATE TABLE recipe_uses (
		recipe TEXT NOT NULL REFERENCES recipes(name) ON DELETE CASCADE,
		seq    INTEGER NOT NULL,
		item   TEXT NOT NULL REFERENCES items(name),
		amount REAL NOT NULL,
		PRIMARY KEY (recipe, seq)
	);
	CREATE TABLE log (
		id          INTEGER PRIMARY KEY AUTOINCREMENT,
		at          TEXT NOT NULL,
		kind        TEXT NOT NULL,
		description TEXT NOT NULL,
		undone      INTEGER NOT NULL DEFAULT 0
	);
	CREATE TABLE log_deltas (
		log_id INTEGER NOT NULL REFERENCES log(id) ON DELETE CASCADE,
		seq    INTEGER NOT NULL,
		item   TEXT NOT NULL REFERENCES items(name),
		delta  REAL NOT NULL,
		PRIMARY KEY (log_id, seq)
	);
	INSERT INTO items (name, kind, unit, seq) VALUES
		('beef-stock', 'product', 'cups', 1),
		('chicken-stock', 'product', 'cups', 2),
		('demi', 'product', 'tbsp', 3),
		('onion', 'ingredient', '', 4),
		('carrot', 'ingredient', '', 5),
		('celery', 'ingredient', '', 6);`,

	// v2: espagnole is made on its own day, so it's tracked as a product.
	// List the beef chain together: beef stock, espagnole, demi, then chicken.
	`INSERT INTO items (name, kind, unit, seq) VALUES ('espagnole', 'product', 'cups', 2);
	UPDATE items SET seq = 1 WHERE name = 'beef-stock';
	UPDATE items SET seq = 3 WHERE name = 'demi';
	UPDATE items SET seq = 4 WHERE name = 'chicken-stock';
	UPDATE items SET seq = 5 WHERE name = 'onion';
	UPDATE items SET seq = 6 WHERE name = 'carrot';
	UPDATE items SET seq = 7 WHERE name = 'celery';`,

	// v3: parsley and thyme, tracked as have (1) or out (0). They start out.
	`INSERT INTO items (name, kind, unit, seq) VALUES
		('parsley', 'herb', 'bunch', 8),
		('thyme', 'herb', 'bunch', 9);`,
}

// migrate brings the schema up to date and returns the version it found and
// the version it left.
func migrate(db *sql.DB) (from, to int, err error) {
	from = -1
	for {
		// Each step runs in an IMMEDIATE transaction (see Open) and re-reads
		// user_version inside it, so concurrent first opens can't both migrate.
		tx, err := db.Begin()
		if err != nil {
			return from, to, err
		}
		var v int
		if err := tx.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil {
			tx.Rollback()
			return from, to, err
		}
		if from < 0 {
			from = v
		}
		to = v
		if v >= len(migrations) {
			return from, to, tx.Rollback()
		}
		if _, err := tx.Exec(migrations[v]); err != nil {
			tx.Rollback()
			return from, to, fmt.Errorf("migration %d: %w", v+1, err)
		}
		if _, err := tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, v+1)); err != nil {
			tx.Rollback()
			return from, to, err
		}
		if err := tx.Commit(); err != nil {
			return from, to, err
		}
	}
}
