package evidencestore

import (
	"context"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

// LoadScope returns the PowerContext scope bound to this connection.
func (s *Store) LoadScope(ctx context.Context, target ports.MemoryTarget) (string, error) {
	if target.Kind != domain.MemoryTargetPowerContext {
		return "", StoreIO
	}
	return s.loadBinding(ctx, target, "")
}

func (s *Store) SaveScope(ctx context.Context, target ports.MemoryTarget, remoteID string) error {
	if target.Kind != domain.MemoryTargetPowerContext {
		return StoreIO
	}
	return s.saveBinding(ctx, target, "", remoteID)
}

// LoadThread returns the Nowledge thread bound to this connection and session.
func (s *Store) LoadThread(ctx context.Context, target ports.MemoryTarget, localID string) (string, error) {
	if target.Kind != domain.MemoryTargetNowledge || localID == "" {
		return "", StoreIO
	}
	return s.loadBinding(ctx, target, localID)
}

func (s *Store) SaveThread(ctx context.Context, target ports.MemoryTarget, localID, remoteID string) error {
	if target.Kind != domain.MemoryTargetNowledge || localID == "" {
		return StoreIO
	}
	return s.saveBinding(ctx, target, localID, remoteID)
}

func (s *Store) loadBinding(ctx context.Context, target ports.MemoryTarget, localID string) (string, error) {
	var remoteID string
	err := s.with(ctx, func(db database) error {
		return db.run(ctx, `SELECT remote_id FROM gateway_bindings
			WHERE kind = ? AND target_id = ? AND local_id = ?`,
			[]any{string(target.Kind), target.ID, localID}, func(row row) error {
				remoteID = row.text(0)
				return nil
			})
	})
	return remoteID, err
}

func (s *Store) saveBinding(ctx context.Context, target ports.MemoryTarget, localID, remoteID string) error {
	if remoteID == "" {
		return StoreIO
	}
	return s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			if err := registerTarget(ctx, db, target); err != nil {
				return err
			}
			err := execute(ctx, db, `INSERT INTO gateway_bindings(kind, target_id, local_id, remote_id)
				SELECT kind, id, ?, ? FROM targets WHERE kind = ? AND id = ? AND dropped = 0
				ON CONFLICT(kind, target_id, local_id) DO UPDATE SET remote_id = excluded.remote_id
				WHERE gateway_bindings.remote_id = excluded.remote_id`,
				localID, remoteID, string(target.Kind), target.ID)
			if err != nil {
				return err
			}
			if db.changes() != 1 {
				return StoreIO
			}
			return nil
		})
	})
}

// BeginSource records intent before the non-idempotent Library POST. An empty
// remote ID on a retry means the server might have committed the previous call.
func (s *Store) BeginSource(ctx context.Context, target ports.MemoryTarget, sourceID string) (remoteID string, retry, queued bool, err error) {
	if target.Kind != domain.MemoryTargetNowledge || sourceID == "" {
		return "", false, false, StoreIO
	}
	err = s.with(ctx, func(db database) error {
		return transaction(ctx, db, func(db database) error {
			args := []any{string(target.Kind), target.ID, sourceID}
			if err := execute(ctx, db, `INSERT INTO nowledge_sources(kind,target_id,source_id) VALUES(?,?,?)
				ON CONFLICT(kind,target_id,source_id) DO NOTHING`, args...); err != nil {
				return err
			}
			retry = db.changes() == 0
			if !retry {
				return nil
			}
			return db.run(ctx, `SELECT remote_id,queued FROM nowledge_sources WHERE kind=? AND target_id=? AND source_id=?`, args, func(r row) error {
				remoteID, queued = r.text(0), r.number(1) != 0
				return nil
			})
		})
	})
	return
}

// SaveSource advances a live delivery without rebinding or recreating a purged row.
func (s *Store) SaveSource(ctx context.Context, target ports.MemoryTarget, sourceID, remoteID string, queued bool) error {
	if target.Kind != domain.MemoryTargetNowledge || sourceID == "" || remoteID == "" {
		return StoreIO
	}
	return s.with(ctx, func(db database) error {
		err := execute(ctx, db, `UPDATE nowledge_sources SET remote_id=?,queued=max(queued,?)
			WHERE kind=? AND target_id=? AND source_id=? AND (remote_id='' OR remote_id=?)`,
			remoteID, flag(queued), string(target.Kind), target.ID, sourceID, remoteID)
		if err != nil {
			return err
		}
		if db.changes() != 1 {
			return StoreIO
		}
		return nil
	})
}
