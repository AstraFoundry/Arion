//go:build sqlcipher && cgo && (darwin || windows || linux)

package evidencestore

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
)

func TestStoreSearchTrigramAndShortScan(t *testing.T) {
	ctx := t.Context()
	store := openStore(t, filepath.Join(t.TempDir(), "search.db"))
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	chinese := fixtureEvidence("chinese", "北京欢迎你", now)
	english := fixtureEvidence("english", "encrypted evidence", now.Add(time.Minute))
	english.AppID = "other.app"
	if count, err := store.Append(ctx, []domain.Evidence{chinese, english}, nil); count != 2 || err != nil {
		t.Fatalf("append: count %d, %v", count, err)
	}
	search := func(scope ports.MemoryScope, query string, want int) {
		t.Helper()
		rows, err := store.Search(ctx, ports.MemorySearch{Scope: scope, Query: query, Limit: 5})
		if err != nil || len(rows) != want {
			t.Fatalf("search %q in %q: count %d, %v", query, scope.AppID, len(rows), err)
		}
	}
	scope := ports.MemoryScope{AppID: chinese.AppID}
	for _, query := range []string{"北", "欢迎", "北京欢", "北京欢迎你"} {
		search(scope, query, 1)
	}
	search(scope, "zz", 0)
	search(scope, "encrypted", 0)
	search(ports.MemoryScope{AppID: english.AppID}, "encrypted", 1)
	search(ports.MemoryScope{AppID: english.AppID}, "en", 1)
}

func TestStoreRetentionPurgeBefore(t *testing.T) {
	ctx := t.Context()
	store := openStore(t, filepath.Join(t.TempDir(), "retention.db"))
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := old.Add(48 * time.Hour)
	target := ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "target"}
	kept := fixtureEvidence("kept", "北京欢迎你", recent)
	expired := fixtureEvidence("expired", "expired evidence", old)
	if count, err := store.Append(ctx, []domain.Evidence{expired, kept}, []ports.MemoryTarget{target}); count != 2 || err != nil {
		t.Fatalf("append: count %d, %v", count, err)
	}
	if err := store.PurgeBefore(ctx, recent); err != nil {
		t.Fatal(err)
	}
	rows, err := store.Search(ctx, ports.MemorySearch{Query: "expired", Limit: 5})
	if err != nil || len(rows) != 0 {
		t.Fatalf("expired text remained: count %d, %v", len(rows), err)
	}
	rows, err = store.Search(ctx, ports.MemorySearch{Query: "北京欢", Limit: 5})
	if err != nil || len(rows) != 1 || rows[0].SourceID != kept.SourceID {
		t.Fatalf("kept text: count %d, %v", len(rows), err)
	}
	due, err := store.Due(ctx, ports.MemoryOutboxQuery{Target: target, Sources: []domain.EvidenceSourceKind{domain.EvidenceSelection}, DueAt: recent, Limit: 10})
	if err != nil || len(due) != 1 || due[0].Evidence.SourceID != kept.SourceID {
		t.Fatalf("purged outbox: count %d, %v", len(due), err)
	}
}

func TestStoreDeleteAllClearsOutboxAndPostings(t *testing.T) {
	ctx := t.Context()
	store := openStore(t, filepath.Join(t.TempDir(), "delete.db"))
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "target"}
	record := fixtureEvidence("one", "北京欢迎你", time.Now())
	if _, err := store.Append(ctx, []domain.Evidence{record}, []ports.MemoryTarget{target}); err != nil {
		t.Fatal(err)
	}
	if err := store.DeleteAll(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err := store.Search(ctx, ports.MemorySearch{Query: "北京欢", Limit: 5})
	if err != nil || len(rows) != 0 {
		t.Fatalf("postings remained: count %d, %v", len(rows), err)
	}
	due, err := store.Due(ctx, ports.MemoryOutboxQuery{Target: target, Sources: []domain.EvidenceSourceKind{domain.EvidenceSelection}, DueAt: time.Now().Add(time.Hour), Limit: 10})
	if err != nil || len(due) != 0 {
		t.Fatalf("outbox remained: count %d, %v", len(due), err)
	}
	record.SourceID = "two"
	record.Text = "fresh evidence"
	if count, err := store.Append(ctx, []domain.Evidence{record}, []ports.MemoryTarget{target}); count != 1 || err != nil {
		t.Fatalf("append after delete: count %d, %v", count, err)
	}
	rows, err = store.Search(ctx, ports.MemorySearch{Query: "北京欢", Limit: 5})
	if err != nil || len(rows) != 0 {
		t.Fatalf("deleted posting returned: count %d, %v", len(rows), err)
	}
	rows, err = store.Search(ctx, ports.MemorySearch{Query: "fresh", Limit: 5})
	if err != nil || len(rows) != 1 {
		t.Fatalf("new posting: count %d, %v", len(rows), err)
	}
}

func TestStoreDropTargetRemovesOnlyThatOutbox(t *testing.T) {
	ctx := t.Context()
	store := openStore(t, filepath.Join(t.TempDir(), "drop.db"))
	first := ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "first"}
	second := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "second"}
	record := fixtureEvidence("one", "北京欢迎你", time.Now())
	if _, err := store.Append(ctx, []domain.Evidence{record}, []ports.MemoryTarget{first, second}); err != nil {
		t.Fatal(err)
	}
	if err := store.DropTarget(ctx, first); err != nil {
		t.Fatal(err)
	}
	query := ports.MemoryOutboxQuery{Sources: []domain.EvidenceSourceKind{domain.EvidenceSelection}, DueAt: time.Now().Add(time.Hour), Limit: 10}
	query.Target = first
	if rows, err := store.Due(ctx, query); err != nil || len(rows) != 0 {
		t.Fatalf("dropped outbox: count %d, %v", len(rows), err)
	}
	query.Target = second
	rows, err := store.Due(ctx, query)
	if err != nil || len(rows) != 1 || rows[0].Evidence.SourceID != record.SourceID {
		t.Fatalf("other outbox: count %d, %v", len(rows), err)
	}
	found, err := store.Search(ctx, ports.MemorySearch{Query: "欢迎", Limit: 5})
	if err != nil || len(found) != 1 {
		t.Fatalf("evidence after drop: count %d, %v", len(found), err)
	}
}

func TestStoreSuppressionSurvivesReopen(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "suppress.db")
	store := openStore(t, path)
	if err := store.Suppress(ctx, "LocalAPI"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openStore(t, path)
	terms, err := store.Suppressed(ctx)
	if err != nil || len(terms) != 1 || terms[0] != "LocalAPI" {
		t.Fatalf("suppression: %v, %v", terms, err)
	}
}

func TestStoreWrongKeyReopen(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "key.db")
	store := openStore(t, path)
	if _, err := store.Append(ctx, []domain.Evidence{fixtureEvidence("one", "北京欢迎你", time.Now())}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, path, testKey(7)); !errors.Is(err, StoreKey) {
		t.Fatalf("wrong key: %v", err)
	}
}

func TestSourceReceiptFollowsOutboxLifetime(t *testing.T) {
	ctx := t.Context()
	target := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "test-target"}
	for _, action := range []string{"disconnect", "purge", "delete"} {
		t.Run(action, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "test.db")
			s := openStore(t, path)
			record := fixtureEvidence("local", "Placeholder evidence", time.Now())
			if _, err := s.Append(ctx, []domain.Evidence{record}, []ports.MemoryTarget{target}); err != nil {
				t.Fatal(err)
			}
			check := func(wantID string, wantRetry, wantQueued bool) {
				t.Helper()
				id, retry, queued, err := s.BeginSource(ctx, target, record.SourceID)
				if err != nil || id != wantID || retry != wantRetry || queued != wantQueued {
					t.Fatalf("receipt = %q, retry %t, queued %t, %v", id, retry, queued, err)
				}
			}
			check("", false, false)
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s = openStore(t, path)
			check("", true, false)
			for _, queued := range []bool{false, true, false} {
				if err := s.SaveSource(ctx, target, record.SourceID, "remote", queued); err != nil {
					t.Fatal(err)
				}
			}
			if err := s.SaveSource(ctx, target, record.SourceID, "other", true); err == nil {
				t.Fatal("rebound a source receipt")
			}
			if err := s.Close(); err != nil {
				t.Fatal(err)
			}
			s = openStore(t, path)
			check("remote", true, true)
			var err error
			switch action {
			case "disconnect":
				err = s.DropTarget(ctx, target)
			case "purge":
				err = s.PurgeBefore(ctx, record.CapturedAt.Add(time.Hour))
			case "delete":
				err = s.DeleteAll(ctx)
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := s.SaveSource(ctx, target, record.SourceID, "remote", true); err == nil {
				t.Fatal("updated a deleted receipt")
			}
			if _, _, _, err := s.BeginSource(ctx, target, record.SourceID); err == nil {
				t.Fatal("created receipt without an outbox entry")
			}
		})
	}
}

func TestUpgradeRechecksOnlyLegacyNowledgeSourceReceiptsOnce(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "old.db")
	store := openStore(t, path)
	nm := ports.MemoryTarget{Kind: domain.MemoryTargetNowledge, ID: "library"}
	pc := ports.MemoryTarget{Kind: domain.MemoryTargetPowerContext, ID: "other"}
	records := []domain.Evidence{fixtureEvidence("source", "Sample one", time.Now()), fixtureEvidence("other", "Sample two", time.Now())}
	if _, err := store.Append(ctx, records, []ports.MemoryTarget{nm, pc}); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := store.BeginSource(ctx, nm, "source"); err != nil {
		t.Fatal(err)
	}
	if err := store.SaveSource(ctx, nm, "source", "remote", true); err != nil {
		t.Fatal(err)
	}
	delivered := map[string]ports.MemoryAttempt{"source": {Delivered: true}, "other": {Delivered: true}}
	for _, target := range []ports.MemoryTarget{pc, nm} {
		if err := store.RecordAttempt(ctx, target, delivered); err != nil {
			t.Fatal(err)
		}
	}
	if err := execute(ctx, store.db, "PRAGMA user_version = 1"); err != nil {
		t.Fatal(err)
	}
	reopen := func() {
		t.Helper()
		if err := store.Close(); err != nil {
			t.Fatal(err)
		}
		store = openStore(t, path)
	}
	check := func(target ports.MemoryTarget, want int) {
		t.Helper()
		rows, err := store.Due(ctx, ports.MemoryOutboxQuery{Target: target, Sources: []domain.EvidenceSourceKind{domain.EvidenceSelection}, DueAt: time.Now(), Limit: 5})
		if err != nil || len(rows) != want || want > 0 && rows[0].Evidence.SourceID != "source" {
			t.Fatalf("due %v after upgrade = %v, %v", target, rows, err)
		}
	}
	reopen()
	check(nm, 1)
	check(pc, 0)
	if id, retry, queued, err := store.BeginSource(ctx, nm, "source"); err != nil || id != "remote" || !retry || !queued {
		t.Fatal("upgrade lost remote binding")
	}
	if err := store.RecordAttempt(ctx, nm, delivered); err != nil {
		t.Fatal(err)
	}
	reopen()
	check(nm, 0)
}
