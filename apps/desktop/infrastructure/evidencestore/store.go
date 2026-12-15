// Package evidencestore persists portal evidence and delivery state.
package evidencestore

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"time"

	"arion.local/core/domain/ports"
)

type Code string

const (
	StoreKey     Code = "STORE_KEY"
	StoreCorrupt Code = "STORE_CORRUPT"
	StoreIO      Code = "STORE_IO"
)

func (c Code) Error() string { return string(c) }

// KeyProvider returns an owned 256-bit key. The caller clears it after use.
// An existing database or sidecar must never cause a replacement key.
type KeyProvider func(ctx context.Context, existing bool) ([]byte, error)

type Store struct {
	db   database
	gate chan struct{}
}

type database interface {
	run(context.Context, string, []any, func(row) error) error
	changes() int
	close() error
}

type row interface {
	text(int) string
	number(int) int
}

var _ ports.EvidenceStore = (*Store)(nil)
var _ ports.SuggestionStore = (*Store)(nil)

func Open(ctx context.Context, path string, provider KeyProvider) (*Store, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if path == "" {
		return nil, StoreIO
	}
	if provider == nil {
		return nil, StoreKey
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, StoreIO
	}
	// SQLITE_OPEN_NOFOLLOW rejects a symlink anywhere in the path, and
	// system folders such as /var on macOS are links. Resolve the parent
	// folder only, so a linked database file itself is still refused.
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return nil, StoreIO
	}
	parent, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return nil, StoreIO
	}
	path = filepath.Join(parent, filepath.Base(path))
	var existing bool
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		info, err := os.Lstat(path + suffix)
		switch {
		case err == nil && info.Mode().IsRegular():
			existing = true
		case errors.Is(err, os.ErrNotExist):
		default:
			return nil, StoreIO
		}
	}
	if existing {
		info, err := os.Lstat(path)
		if err != nil || info.Size() == 0 {
			return nil, StoreCorrupt
		}
	}
	if !nativeAvailable() {
		return nil, StoreIO
	}
	key, err := provider(ctx, existing)
	defer clear(key)
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil || len(key) != 32 {
		return nil, StoreKey
	}
	db, err := openNative(ctx, path, key, existing)
	if err != nil {
		return nil, err
	}
	store := &Store{db: db, gate: make(chan struct{}, 1)}
	if err := store.initialize(ctx, existing); err != nil {
		return nil, errors.Join(err, db.close())
	}
	return store, nil
}

func (s *Store) Close() error {
	s.gate <- struct{}{}
	defer func() { <-s.gate }()
	if s.db == nil {
		return nil
	}
	if err := s.db.close(); err != nil {
		return err
	}
	s.db = nil
	return nil
}

func (s *Store) with(ctx context.Context, work func(database) error) error {
	select {
	case s.gate <- struct{}{}:
		defer func() { <-s.gate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if s.db == nil {
		return StoreIO
	}
	return work(s.db)
}

func execute(ctx context.Context, db database, sql string, params ...any) error {
	return db.run(ctx, sql, params, nil)
}

func transaction(ctx context.Context, db database, work func(database) error) (err error) {
	if err := execute(ctx, db, "BEGIN IMMEDIATE"); err != nil {
		return err
	}
	committed := false
	defer func() {
		if !committed {
			err = errors.Join(err, execute(context.WithoutCancel(ctx), db, "ROLLBACK"))
		}
	}()
	if err := work(db); err != nil {
		return err
	}
	if err := execute(ctx, db, "COMMIT"); err != nil {
		return err
	}
	committed = true
	return nil
}

const dateFormat = "2006-01-02T15:04:05.000000000Z"

func timestamp(value time.Time) string {
	return value.UTC().Format(dateFormat)
}
