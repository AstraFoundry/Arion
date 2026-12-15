package evidencestore

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode/utf8"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

func (s *Store) Append(ctx context.Context, records []domain.Evidence, targets []ports.MemoryTarget) (int, error) {
	count := 0
	err := s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			for _, target := range targets {
				if err := registerTarget(ctx, db, target); err != nil {
					return err
				}
			}
			for _, record := range records {
				if err := record.Validate(); err != nil {
					return err
				}
				body, err := json.Marshal(record)
				if err != nil {
					return StoreIO
				}
				err = execute(ctx, db, `INSERT INTO evidence(source_id, source_kind, captured_at, app_id, host, repository, body)
					VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT(source_id) DO NOTHING`,
					record.SourceID, string(record.SourceKind), timestamp(record.CapturedAt), record.AppID, record.URLHost, record.Repository, string(body))
				if err != nil {
					return err
				}
				if db.changes() == 1 {
					count++
					err := execute(ctx, db, "INSERT INTO evidence_fts(rowid, text) VALUES (last_insert_rowid(), ?)", record.Text)
					if err != nil {
						return err
					}
				}
				for _, target := range targets {
					err := execute(ctx, db, `INSERT INTO outbox(kind, target_id, source_id)
						SELECT kind, id, ? FROM targets WHERE kind = ? AND id = ? AND dropped = 0
						ON CONFLICT(kind, target_id, source_id) DO NOTHING`, record.SourceID, string(target.Kind), target.ID)
					if err != nil {
						return err
					}
				}
			}
			return nil
		})
	})
	if err != nil {
		return 0, err
	}
	return count, nil
}

func (s *Store) Search(ctx context.Context, query ports.MemorySearch) ([]domain.Evidence, error) {
	if strings.TrimSpace(query.Query) == "" || query.Limit <= 0 {
		return nil, ctx.Err()
	}
	if !utf8.ValidString(query.Query) || strings.ContainsRune(query.Query, 0) {
		return nil, StoreIO
	}
	return s.readEvidence(ctx, query.Scope, query.Query, query.Limit)
}

func (s *Store) TermStatistics(ctx context.Context, scope ports.MemoryScope) ([]domain.Evidence, error) {
	return s.readEvidence(ctx, scope, "", 0)
}

func (s *Store) readEvidence(ctx context.Context, scope ports.MemoryScope, query string, limit int) ([]domain.Evidence, error) {
	sql := "SELECT e.body FROM evidence e WHERE "
	var args []any
	if utf8.RuneCountInString(query) >= 3 {
		sql += "e.rowid IN (SELECT rowid FROM evidence_fts WHERE evidence_fts MATCH ?) AND "
		args = append(args, `"`+strings.ReplaceAll(query, `"`, `""`)+`"`)
	}
	sql += `(? = '' OR e.app_id = ?) AND (? = '' OR e.host = ?) AND (? = '' OR e.repository = ?)
		ORDER BY e.captured_at DESC, e.source_id`
	args = append(args, scope.AppID, scope.AppID, scope.Host, scope.Host, scope.Repository, scope.Repository)
	scan := query != "" && utf8.RuneCountInString(query) < 3
	if limit > 0 && !scan {
		sql += " LIMIT ?"
		args = append(args, limit)
	}
	var records []domain.Evidence
	err := s.with(ctx, func(db database) error {
		return db.run(ctx, sql, args, func(row row) error {
			var record domain.Evidence
			if err := decodeEvidence(row.text(0), &record); err != nil {
				return err
			}
			if scan && !strings.Contains(strings.ToLower(record.Text), strings.ToLower(query)) {
				return nil
			}
			records = append(records, record)
			if scan && len(records) == limit {
				return errSearchLimit
			}
			return nil
		})
	})
	if err != nil && err != errSearchLimit {
		return nil, err
	}
	return records, nil
}

const errSearchLimit Code = "search_limit"

func decodeEvidence(body string, record *domain.Evidence) error {
	if json.Unmarshal([]byte(body), record) != nil || record.Validate() != nil {
		return StoreCorrupt
	}
	return nil
}

func (s *Store) PurgeBefore(ctx context.Context, cutoff time.Time) error {
	return s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			return execute(ctx, db, "DELETE FROM evidence WHERE captured_at < ?", timestamp(cutoff))
		})
	})
}

func (s *Store) DeleteAll(ctx context.Context) error {
	return s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			if err := execute(ctx, db, "DELETE FROM evidence"); err != nil {
				return err
			}
			if err := execute(ctx, db, "DELETE FROM agent_cursors"); err != nil {
				return err
			}
			return execute(ctx, db, "UPDATE agent_activations SET since = ?", timestamp(time.Now()))
		})
	})
}

func (s *Store) Suppressed(ctx context.Context) ([]string, error) {
	var terms []string
	err := s.with(ctx, func(db database) error {
		return db.run(ctx, "SELECT term FROM suppression ORDER BY term", nil, func(row row) error {
			terms = append(terms, row.text(0))
			return nil
		})
	})
	return terms, err
}

func (s *Store) Suppress(ctx context.Context, term string) error {
	return s.with(ctx, func(db database) error {
		return execute(ctx, db, "INSERT INTO suppression(term) VALUES (?) ON CONFLICT(term) DO NOTHING", term)
	})
}
