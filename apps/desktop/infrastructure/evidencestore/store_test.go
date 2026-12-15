//go:build sqlcipher && cgo && (darwin || windows || linux)

package evidencestore

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

const canary = "Placeholder encrypted evidence canary 北京欢迎你"

func testKey(value byte) KeyProvider {
	return func(context.Context, bool) ([]byte, error) {
		return bytes.Repeat([]byte{value}, 32), nil
	}
}

func openStore(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(t.Context(), path, testKey(51))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func fixtureEvidence(id, text string, at time.Time) domain.Evidence {
	return domain.Evidence{
		SourceKind: domain.EvidenceSelection, SourceID: id, Text: text,
		CapturedAt: at, AppID: "example.app",
	}
}

func TestStoreKeyAndPageAuthentication(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "evidence.db")
	store := openStore(t, path)
	if _, err := store.Append(ctx, []domain.Evidence{fixtureEvidence("placeholder", canary, time.Now())}, nil); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"", "-wal", "-journal", "-shm"} {
		data, err := os.ReadFile(path + suffix)
		if errors.Is(err, os.ErrNotExist) && (suffix == "-journal" || suffix == "-shm") {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte(canary)) || bytes.Contains(data, []byte("encrypted evidence canary")) {
			t.Fatalf("plaintext in %q", suffix)
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	missing := func(_ context.Context, existing bool) ([]byte, error) {
		if !existing {
			t.Fatal("existing store requested replacement key")
		}
		return nil, os.ErrNotExist
	}
	for _, provider := range []KeyProvider{testKey(52), missing} {
		if _, err := Open(ctx, path, provider); !errors.Is(err, StoreKey) {
			t.Fatalf("key failure: %v", err)
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const secondPageByte = 4096 + 100
	if len(data) <= secondPageByte {
		t.Fatal("fixture lacks a second page")
	}
	data[secondPageByte] ^= 0x80
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, path, testKey(51)); !errors.Is(err, StoreCorrupt) {
		t.Fatalf("page authentication failure: %v", err)
	}
}

func TestStoreEvidenceAndOutbox(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "evidence.db")
	store := openStore(t, path)
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := old.Add(24 * time.Hour)
	a := fixtureEvidence("old", canary, old)
	b := fixtureEvidence("recent", "Placeholder newer record", recent)
	target := ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "target"}
	query := ports.MemoryOutboxQuery{
		Target: target, Sources: []domain.EvidenceSourceKind{domain.EvidenceSelection}, DueAt: recent, Limit: 10,
	}
	if count, err := store.Append(ctx, []domain.Evidence{a, {}}, []ports.MemoryTarget{target}); count != 0 || err == nil {
		t.Fatalf("expected append rollback: count %d, %v", count, err)
	}
	if rows, err := store.Due(ctx, query); len(rows) != 0 || err != nil {
		t.Fatalf("outbox remained after rollback: count %d, %v", len(rows), err)
	}
	if count, err := store.Append(ctx, []domain.Evidence{a, b}, []ports.MemoryTarget{target}); count != 2 || err != nil {
		t.Fatalf("append: count %d, %v", count, err)
	}
	search := func(text string, count int) {
		t.Helper()
		rows, err := store.Search(ctx, ports.MemorySearch{Scope: ports.MemoryScope{AppID: a.AppID}, Query: text, Limit: 3})
		if len(rows) != count || err != nil {
			t.Fatalf("search: count %d, %v", len(rows), err)
		}
	}
	for _, term := range []string{"北", "北京", "北京欢迎", "ENCRYPTED evidence"} {
		search(term, 1)
	}
	attempt := ports.MemoryAttempt{Failures: 2, RetryAt: recent.Add(time.Minute), Failure: ports.MemoryCodeUnreachable}
	if err := store.RecordAttempt(ctx, target, map[string]ports.MemoryAttempt{a.SourceID: attempt}); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveScope(ctx, target, "bound-scope"); err != nil {
		t.Fatal(err)
	}
	a.Text = "Placeholder replacement"
	if count, err := store.Append(ctx, []domain.Evidence{a}, []ports.MemoryTarget{target}); count != 0 || err != nil {
		t.Fatalf("replay: count %d, %v", count, err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openStore(t, path)
	search("replacement", 0)
	search("北京欢迎", 1)
	if scope, err := store.LoadScope(ctx, target); scope != "bound-scope" || err != nil {
		t.Fatalf("reopened scope: %q, %v", scope, err)
	}
	rows, err := store.Due(ctx, query)
	if err != nil || len(rows) != 1 || rows[0].Evidence.SourceID != b.SourceID {
		t.Fatalf("future attempt appeared: count %d, %v", len(rows), err)
	}
	query.DueAt = attempt.RetryAt
	rows, err = store.Due(ctx, query)
	if err != nil || len(rows) != 2 || rows[0].Evidence.SourceID != a.SourceID || rows[0].Attempt != attempt {
		t.Fatalf("attempt did not survive reopen: count %d, %v", len(rows), err)
	}
	if err := store.PurgeBefore(ctx, recent); err != nil {
		t.Fatal(err)
	}
	search("北京欢迎", 0)
	rows, err = store.Due(ctx, query)
	if err != nil || len(rows) != 1 || rows[0].Evidence.SourceID != b.SourceID {
		t.Fatalf("retained outbox: count %d, %v", len(rows), err)
	}
	if err := store.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	search("Placeholder", 0)
	if rows, err := store.Due(ctx, query); err != nil || len(rows) != 0 {
		t.Fatalf("deleted outbox: count %d, %v", len(rows), err)
	}
}
