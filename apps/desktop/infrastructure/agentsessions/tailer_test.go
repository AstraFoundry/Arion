package agentsessions

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
)

type cursors map[string]Cursor

func (c cursors) Load(_ context.Context, key string) (Cursor, error) {
	return c[key], nil
}

func (c cursors) Save(_ context.Context, key string, cursor Cursor) error {
	c[key] = cursor
	return nil
}

func TestScanSessions(t *testing.T) {
	tests := []struct {
		client  application.AgentClient
		fixture string
		path    []string
	}{
		{application.AgentClaudeCode, "claude.jsonl", []string{".claude", "projects", "example", "session.jsonl"}},
		{application.AgentCodex, "codex.jsonl", []string{".codex", "sessions", "2026", "01", "01", "rollout-example.jsonl"}},
	}
	for _, tt := range tests {
		t.Run(string(tt.client), func(t *testing.T) {
			ctx := context.Background()
			home := t.TempDir()
			enabled := time.Date(2026, 1, 1, 0, 0, 10, 0, time.UTC)
			store := cursors{}
			versions := Versions{ClaudeCode: []string{"2.1.207"}, Codex: []string{"0.200.0"}}
			tailer := New(home, store, versions)
			if present, err := tailer.Present(tt.client); present || err != nil {
				t.Fatalf("missing directory: %v, %v", present, err)
			}
			fixture, err := os.ReadFile(filepath.Join("testdata", tt.fixture))
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(append([]string{home}, tt.path...)...)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			write := func(data []byte) {
				t.Helper()
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(bytes.TrimSuffix(fixture, []byte("\n")))
			if present, err := tailer.Present(tt.client); !present || err != nil {
				t.Fatalf("existing directory: %v, %v", present, err)
			}
			var seen []domain.Evidence
			scan := func() error {
				return tailer.Scan(ctx, tt.client, enabled, func(_ context.Context, rows []domain.Evidence) error {
					seen = append(seen, rows...)
					return nil
				})
			}
			if err := scan(); err != nil || len(seen) != 0 {
				t.Fatalf("incomplete turn: count %d, %v", len(seen), err)
			}
			tailer = New(home, store, versions)
			write(fixture)
			if err := scan(); err != nil || len(seen) != 2 {
				t.Fatalf("complete turn: count %d, %v", len(seen), err)
			}
			if seen[0].Text != "Placeholder prompt" || seen[1].Text != "Placeholder reply" ||
				seen[0].AgentRole != domain.AgentRoleUser || seen[1].AgentRole != domain.AgentRoleAssistant ||
				seen[0].AgentTurn == "" || seen[1].AgentTurn == "" || seen[0].AgentTurn == seen[1].AgentTurn {
				t.Fatal("unexpected prompt or reply")
			}
			tailer = New(home, store, versions)
			if err := scan(); err != nil || len(seen) != 2 {
				t.Fatalf("reopen replay: count %d, %v", len(seen), err)
			}
			unknown := []byte("{\"type\":\"unknown\",\"timestamp\":\"2026-01-01T00:00:15Z\"}\n")
			write(append(bytes.Clone(fixture), unknown...))
			if err := scan(); err != ParseFailed {
				t.Fatalf("unknown shape: %v", err)
			}
			write(append(append(bytes.Clone(fixture), unknown...), fixture...))
			if err := scan(); err != ParseFailed || len(seen) != 2 {
				t.Fatalf("blocked file: count %d, %v", len(seen), err)
			}
			tailer = New(home, cursors{}, Versions{})
			if err := scan(); err != ParseFailed || len(seen) != 2 {
				t.Fatalf("unknown version: count %d, %v", len(seen), err)
			}
		})
	}
}
