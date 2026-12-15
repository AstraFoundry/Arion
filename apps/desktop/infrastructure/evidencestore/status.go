package evidencestore

import (
	"context"
	"encoding/json"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
	"arion.local/desktop/infrastructure/agentsessions"
)

// SourceCounts returns counts without reading evidence bodies.
func (s *Store) SourceCounts(ctx context.Context) (map[domain.EvidenceSourceKind]int, error) {
	counts := make(map[domain.EvidenceSourceKind]int)
	err := s.with(ctx, func(db database) error {
		return db.run(ctx, "SELECT source_kind, count(*) FROM evidence GROUP BY source_kind", nil, func(r row) error {
			counts[domain.EvidenceSourceKind(r.text(0))] = r.number(1)
			return nil
		})
	})
	return counts, err
}

// Load reads the encrypted checkpoint for a session file's opaque ID.
func (s *Store) Load(ctx context.Context, key string) (agentsessions.Cursor, error) {
	var cursor agentsessions.Cursor
	err := s.with(ctx, func(db database) error {
		return db.run(ctx, "SELECT body FROM agent_cursors WHERE id = ?", []any{key}, func(r row) error {
			if json.Unmarshal([]byte(r.text(0)), &cursor) != nil {
				return StoreCorrupt
			}
			return nil
		})
	})
	return cursor, err
}

// Save writes the encrypted checkpoint for a session file's opaque ID.
func (s *Store) Save(ctx context.Context, key string, cursor agentsessions.Cursor) error {
	data, err := json.Marshal(cursor)
	if err != nil {
		return StoreIO
	}
	return s.with(ctx, func(db database) error {
		return execute(ctx, db, "INSERT INTO agent_cursors(id, body) VALUES (?, ?) ON CONFLICT(id) DO UPDATE SET body = excluded.body", key, string(data))
	})
}

// AgentActivation loads the previous enable time or saves an explicit change.
func (s *Store) AgentActivation(ctx context.Context, client application.AgentClient, since time.Time, restore bool) (time.Time, error) {
	err := s.with(ctx, func(db database) error {
		if restore {
			err := db.run(ctx, "SELECT since FROM agent_activations WHERE client = ?", []any{string(client)}, func(r row) error {
				var err error
				since, err = time.Parse(dateFormat, r.text(0))
				if err != nil {
					return StoreCorrupt
				}
				return nil
			})
			if err != nil {
				return err
			}
		}
		if since.IsZero() {
			return execute(ctx, db, "DELETE FROM agent_activations WHERE client = ?", string(client))
		}
		return execute(ctx, db, "INSERT INTO agent_activations(client, since) VALUES (?, ?) ON CONFLICT(client) DO UPDATE SET since = excluded.since",
			string(client), timestamp(since))
	})
	return since, err
}
