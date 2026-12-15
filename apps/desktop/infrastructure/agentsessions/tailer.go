// Package agentsessions reads local agent transcripts without modifying them.
package agentsessions

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
)

type Code string

const (
	ParseFailed Code = "PARSE_FAILED"
	Unreadable  Code = "UNREADABLE"
	maxLine          = 4 << 20
)

func (c Code) Error() string { return string(c) }

// Cursor describes a byte checkpoint and a guard against replacement or
// truncation. It contains no path, transcript text or session identity.
type Cursor struct {
	Offset         int64
	Anchor         [32]byte
	Blocked        bool
	DiscardPartial bool
}

type CursorStore interface {
	Load(context.Context, string) (Cursor, error)
	Save(context.Context, string, Cursor) error
}

type Versions struct {
	ClaudeCode []string
	Codex      []string
}

type Tailer struct {
	home     string
	store    CursorStore
	versions Versions
}

func New(home string, store CursorStore, versions Versions) *Tailer {
	return &Tailer{home, store, Versions{slices.Clone(versions.ClaudeCode), slices.Clone(versions.Codex)}}
}

func (t *Tailer) root(client application.AgentClient) (string, error) {
	if t.home == "" {
		return "", Unreadable
	}
	switch client {
	case application.AgentClaudeCode:
		return filepath.Join(t.home, ".claude", "projects"), nil
	case application.AgentCodex:
		return filepath.Join(t.home, ".codex", "sessions"), nil
	default:
		return "", Unreadable
	}
}

func (t *Tailer) Present(client application.AgentClient) (bool, error) {
	root, err := t.root(client)
	if err != nil {
		return false, err
	}
	info, err := os.Lstat(root)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil || !info.IsDir() {
		return false, Unreadable
	}
	return true, nil
}

// Scan reads complete lines with capture timestamps at or after enabledAt.
// Use the same activation time across polls and restart. Call serially per
// client. The sink must accept replay by stable identity if a checkpoint
// cannot be saved. Sink failures leave the checkpoint eligible for replay.
func (t *Tailer) Scan(ctx context.Context, client application.AgentClient, enabledAt time.Time, emit func(context.Context, []domain.Evidence) error) error {
	if enabledAt.IsZero() || emit == nil || t.store == nil {
		return Unreadable
	}
	present, err := t.Present(client)
	if err != nil || !present {
		return err
	}
	root, err := t.root(client)
	if err != nil {
		return err
	}
	var status error
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, readErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if readErr != nil {
			status = Unreadable
			return nil
		}
		if entry.IsDir() || !entry.Type().IsRegular() || !sessionFile(client, root, path) {
			return nil
		}
		input := filepath.Clean(path) + "\x00" + string(client) + "\x00" + enabledAt.UTC().Format(time.RFC3339Nano)
		key := sha256.Sum256([]byte(input))
		err := t.scanFile(ctx, client, path, hex.EncodeToString(key[:]), enabledAt, emit)
		switch err {
		case nil:
			return nil
		case ParseFailed:
			if status == nil {
				status = err
			}
			return nil
		case Unreadable:
			status = err
			return nil
		default:
			return err
		}
	})
	if err != nil {
		return err
	}
	return status
}

func sessionFile(client application.AgentClient, root, path string) bool {
	name := filepath.Base(path)
	if !strings.HasSuffix(name, ".jsonl") {
		return false
	}
	if client == application.AgentClaudeCode {
		return true
	}
	relative, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	parts := strings.Split(relative, string(filepath.Separator))
	if len(parts) != 4 || !strings.HasPrefix(name, "rollout-") {
		return false
	}
	_, err = time.Parse("2006/01/02", strings.Join(parts[:3], "/"))
	return err == nil
}

func readLine(reader *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, err := reader.ReadSlice('\n')
		if len(line)+len(part) > maxLine {
			return nil, ParseFailed
		}
		if err != bufio.ErrBufferFull {
			return append(line, part...), err
		}
		line = append(line, part...)
	}
}

func fingerprint(file *os.File, offset int64) ([32]byte, error) {
	var bytes [512]byte
	size := min(offset, int64(len(bytes)/2))
	if _, err := file.ReadAt(bytes[:size], 0); err != nil {
		return [32]byte{}, Unreadable
	}
	if _, err := file.ReadAt(bytes[len(bytes)/2:len(bytes)/2+int(size)], offset-size); err != nil {
		return [32]byte{}, Unreadable
	}
	return sha256.Sum256(bytes[:]), nil
}

func seek(file *os.File, offset int64) (*bufio.Reader, error) {
	if _, err := file.Seek(offset, io.SeekStart); err != nil {
		return nil, Unreadable
	}
	return bufio.NewReader(file), nil
}
