package evidencestore

import (
	"context"
	"strings"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

func registerTarget(ctx context.Context, db database, target ports.MemoryTarget) error {
	if target.ID == "" || (target.Kind != domain.MemoryTargetPowerContext && target.Kind != domain.MemoryTargetNowledge) {
		return StoreIO
	}
	return execute(ctx, db, "INSERT INTO targets(kind, id) VALUES (?, ?) ON CONFLICT(kind, id) DO NOTHING", string(target.Kind), target.ID)
}

func (s *Store) Due(ctx context.Context, query ports.MemoryOutboxQuery) ([]ports.MemoryOutboxEntry, error) {
	if query.Limit <= 0 || len(query.Sources) == 0 {
		return nil, ctx.Err()
	}
	var entries []ports.MemoryOutboxEntry
	err := s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			if err := registerTarget(ctx, db, query.Target); err != nil {
				return err
			}
			selected, err := dueEntries(ctx, db, query)
			if err != nil {
				return err
			}
			for _, entry := range selected {
				err := execute(ctx, db, `INSERT INTO outbox(kind, target_id, source_id) VALUES (?, ?, ?)
					ON CONFLICT(kind, target_id, source_id) DO NOTHING`,
					string(query.Target.Kind), query.Target.ID, entry.Evidence.SourceID)
				if err != nil {
					return err
				}
			}
			entries = selected
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

func dueEntries(ctx context.Context, db database, query ports.MemoryOutboxQuery) ([]ports.MemoryOutboxEntry, error) {
	args := []any{string(query.Target.Kind), query.Target.ID}
	var marks []string
	for _, source := range query.Sources {
		marks = append(marks, "?")
		args = append(args, string(source))
	}
	args = append(args, timestamp(query.DueAt), query.Limit)
	sql := `SELECT e.body, o.failures, o.retry_at, o.failure FROM evidence e
		JOIN targets t ON t.kind = ? AND t.id = ? AND t.dropped = 0
		LEFT JOIN outbox o ON o.kind = t.kind AND o.target_id = t.id AND o.source_id = e.source_id
		WHERE e.source_kind IN (` + strings.Join(marks, ",") + `)
		AND (o.source_id IS NULL OR (o.delivered = 0 AND o.terminal = 0 AND o.retry_at <= ?))
		ORDER BY e.captured_at, e.rowid LIMIT ?`
	var entries []ports.MemoryOutboxEntry
	err := db.run(ctx, sql, args, func(row row) error {
		var entry ports.MemoryOutboxEntry
		if err := decodeEvidence(row.text(0), &entry.Evidence); err != nil {
			return err
		}
		entry.Attempt.Failures = row.number(1)
		if entry.Attempt.Failures < 0 {
			return StoreCorrupt
		}
		if retry := row.text(2); retry != "" {
			parsed, err := time.Parse(dateFormat, retry)
			if err != nil {
				return StoreCorrupt
			}
			entry.Attempt.RetryAt = parsed
		}
		entry.Attempt.Failure = ports.MemoryFailureCode(row.text(3))
		entries = append(entries, entry)
		return nil
	})
	return entries, err
}

func (s *Store) RecordAttempt(ctx context.Context, target ports.MemoryTarget, attempts map[string]ports.MemoryAttempt) error {
	return s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			for sourceID, attempt := range attempts {
				if attempt.Failures < 0 || (attempt.Delivered && attempt.Terminal) {
					return StoreIO
				}
				retry := ""
				if !attempt.RetryAt.IsZero() {
					retry = timestamp(attempt.RetryAt)
				}
				err := execute(ctx, db, `UPDATE outbox SET failures = ?, retry_at = ?, failure = ?, delivered = ?, terminal = ?
					WHERE kind = ? AND target_id = ? AND source_id = ? AND delivered = 0 AND terminal = 0`,
					attempt.Failures, retry, string(attempt.Failure), flag(attempt.Delivered), flag(attempt.Terminal), string(target.Kind), target.ID, sourceID)
				if err != nil {
					return err
				}
			}
			return nil
		})
	})
}

func flag(enabled bool) int {
	if enabled {
		return 1
	}
	return 0
}

func (s *Store) DropTarget(ctx context.Context, target ports.MemoryTarget) error {
	return s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			if err := registerTarget(ctx, db, target); err != nil {
				return err
			}
			if err := execute(ctx, db, "UPDATE targets SET dropped = 1 WHERE kind = ? AND id = ?", string(target.Kind), target.ID); err != nil {
				return err
			}
			if err := execute(ctx, db, "DELETE FROM gateway_bindings WHERE kind = ? AND target_id = ?", string(target.Kind), target.ID); err != nil {
				return err
			}
			return execute(ctx, db, "DELETE FROM outbox WHERE kind = ? AND target_id = ?", string(target.Kind), target.ID)
		})
	})
}

// ResumeTarget makes pending attempts due after a successful health check.
func (s *Store) ResumeTarget(ctx context.Context, target ports.MemoryTarget) error {
	return s.with(ctx, func(db database) error {
		return execute(ctx, db, `UPDATE outbox SET retry_at = '', failures = 0, failure = '', terminal = 0
			WHERE kind = ? AND target_id = ? AND delivered = 0`, string(target.Kind), target.ID)
	})
}

// DeliveryCounts counts retained deliveries and pending allowed evidence.
func (s *Store) DeliveryCounts(ctx context.Context, target ports.MemoryTarget, sources []domain.EvidenceSourceKind) (pending, delivered int, err error) {
	args := make([]any, 0, len(sources)+2)
	marks := make([]string, 0, len(sources))
	for _, source := range sources {
		marks = append(marks, "?")
		args = append(args, string(source))
	}
	args = append(args, string(target.Kind), target.ID)
	err = s.with(ctx, func(db database) error {
		return db.run(ctx, `SELECT count(CASE WHEN coalesce(o.delivered, 0) = 0 AND e.source_kind IN (`+strings.Join(marks, ",")+`)
			THEN 1 END), count(CASE WHEN o.delivered = 1 THEN 1 END)
			FROM evidence e LEFT JOIN outbox o ON o.source_id = e.source_id AND o.kind = ? AND o.target_id = ?`,
			args, func(row row) error {
				pending, delivered = row.number(0), row.number(1)
				return nil
			})
	})
	return pending, delivered, err
}
