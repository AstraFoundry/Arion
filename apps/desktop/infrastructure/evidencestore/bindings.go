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
