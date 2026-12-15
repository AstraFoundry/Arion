package evidencestore

import "context"

const (
	applicationID = 1095911758
	schemaVersion = 1
)

var schema = []string{
	`CREATE TABLE evidence (
		source_id TEXT NOT NULL UNIQUE, source_kind TEXT NOT NULL,
		captured_at TEXT NOT NULL, app_id TEXT NOT NULL, host TEXT NOT NULL, repository TEXT NOT NULL,
		body TEXT NOT NULL)`,
	`CREATE INDEX evidence_time ON evidence(captured_at, source_id)`,
	`CREATE VIRTUAL TABLE evidence_fts USING fts5(text, tokenize='trigram')`,
	`CREATE TRIGGER evidence_erase AFTER DELETE ON evidence BEGIN
		DELETE FROM evidence_fts WHERE rowid = old.rowid;
	END`,
	`CREATE TABLE targets (
		kind TEXT NOT NULL, id TEXT NOT NULL, dropped INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(kind, id)) WITHOUT ROWID`,
	`CREATE TABLE outbox (
		kind TEXT NOT NULL, target_id TEXT NOT NULL, source_id TEXT NOT NULL,
		failures INTEGER NOT NULL DEFAULT 0, retry_at TEXT NOT NULL DEFAULT '',
		failure TEXT NOT NULL DEFAULT '', delivered INTEGER NOT NULL DEFAULT 0,
		terminal INTEGER NOT NULL DEFAULT 0,
		PRIMARY KEY(kind, target_id, source_id),
		FOREIGN KEY(kind, target_id) REFERENCES targets(kind, id),
		FOREIGN KEY(source_id) REFERENCES evidence(source_id) ON DELETE CASCADE) WITHOUT ROWID`,
	`CREATE INDEX outbox_evidence ON outbox(source_id)`,
	`CREATE TABLE gateway_bindings (
		kind TEXT NOT NULL, target_id TEXT NOT NULL, local_id TEXT NOT NULL, remote_id TEXT NOT NULL,
		PRIMARY KEY(kind, target_id, local_id),
		FOREIGN KEY(kind, target_id) REFERENCES targets(kind, id)) WITHOUT ROWID`,
	`CREATE TABLE suppression (term TEXT PRIMARY KEY NOT NULL) WITHOUT ROWID`,
	`INSERT INTO evidence_fts(evidence_fts, rank) VALUES('secure-delete', 1)`,
	`PRAGMA application_id = 1095911758`,
	`PRAGMA user_version = 1`,
}

func (s *Store) initialize(ctx context.Context, existing bool) error {
	db := s.db
	for _, pragma := range []string{
		"PRAGMA temp_store=MEMORY", "PRAGMA foreign_keys=ON",
		"PRAGMA secure_delete=ON", "PRAGMA synchronous=FULL",
	} {
		if err := execute(ctx, db, pragma); err != nil {
			return err
		}
	}
	if existing {
		var application, version int
		err := db.run(ctx, "PRAGMA application_id", nil, func(row row) error {
			application = row.number(0)
			return nil
		})
		if err != nil {
			return err
		}
		if err := db.run(ctx, "PRAGMA user_version", nil, func(row row) error {
			version = row.number(0)
			return nil
		}); err != nil {
			return err
		}
		if application != applicationID || version != schemaVersion {
			return StoreCorrupt
		}
		// An empty result means the page authentication checks passed.
		if err := db.run(ctx, "PRAGMA cipher_integrity_check", nil, func(row) error { return StoreCorrupt }); err != nil {
			return err
		}
	} else if err := transaction(ctx, db, func(db database) error {
		for _, sql := range schema {
			if err := execute(ctx, db, sql); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := transaction(ctx, db, func(db database) error {
		if err := execute(ctx, db, "CREATE TABLE IF NOT EXISTS agent_cursors (id TEXT PRIMARY KEY NOT NULL, body TEXT NOT NULL) WITHOUT ROWID"); err != nil {
			return err
		}
		if err := execute(ctx, db, `CREATE TABLE IF NOT EXISTS nowledge_sources (
			kind TEXT NOT NULL, target_id TEXT NOT NULL, source_id TEXT NOT NULL,
			remote_id TEXT NOT NULL DEFAULT '', queued INTEGER NOT NULL DEFAULT 0,
			PRIMARY KEY(kind, target_id, source_id),
			FOREIGN KEY(kind, target_id, source_id) REFERENCES outbox(kind, target_id, source_id)
			ON DELETE CASCADE) WITHOUT ROWID`); err != nil {
			return err
		}
		return execute(ctx, db, "CREATE TABLE IF NOT EXISTS agent_activations (client TEXT PRIMARY KEY NOT NULL, since TEXT NOT NULL) WITHOUT ROWID")
	}); err != nil {
		return err
	}
	var mode string
	err := db.run(ctx, "PRAGMA journal_mode=WAL", nil, func(row row) error {
		mode = row.text(0)
		return nil
	})
	if err != nil {
		return err
	}
	if mode != "wal" {
		return StoreIO
	}
	return nil
}
