package agentsessions

import (
	"context"
	"errors"
	"io"
	"os"
	"time"

	"arion.local/core/application"
	"arion.local/core/domain"
)

type adapter interface {
	read([]byte) ([]domain.Evidence, error)
	pending() bool
}

func (t *Tailer) scanFile(ctx context.Context, client application.AgentClient, path, key string, since time.Time, emit func(context.Context, []domain.Evidence) error) error {
	before, err := os.Lstat(path)
	if err != nil || !before.Mode().IsRegular() {
		return Unreadable
	}
	file, err := os.Open(path)
	if err != nil {
		return Unreadable
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !os.SameFile(before, info) {
		return Unreadable
	}
	cursor, err := t.store.Load(ctx, key)
	if err != nil {
		return cursorFailure(ctx)
	}
	if cursor.Offset < 0 {
		return Unreadable
	}
	if cursor.Offset > 0 && cursor.Offset <= info.Size() {
		anchor, err := fingerprint(file, cursor.Offset)
		if err != nil {
			return err
		}
		if cursor.Anchor != anchor {
			cursor = Cursor{}
		}
	} else if cursor.Offset > info.Size() {
		cursor = Cursor{}
	}
	if cursor.Blocked {
		return ParseFailed
	}
	if cursor.Offset == 0 && info.ModTime().Before(since) && info.Size() > 0 {
		var last [1]byte
		if _, err := file.ReadAt(last[:], info.Size()-1); err != nil {
			return Unreadable
		}
		return t.save(ctx, file, key, Cursor{Offset: info.Size(), DiscardPartial: last[0] != '\n'})
	}
	if cursor.Offset == info.Size() {
		return nil
	}
	var parser adapter = &claudeParser{versions: t.versions.ClaudeCode, since: since}
	if client == application.AgentCodex {
		header, err := seek(file, 0)
		if err != nil {
			return err
		}
		line, err := readLine(header)
		switch {
		case errors.Is(err, io.EOF):
			return nil
		case err != nil && err != ParseFailed:
			return Unreadable
		}
		parsed := &codexParser{versions: t.versions.Codex, since: since}
		if err == ParseFailed || !parsed.header(line) {
			return t.block(ctx, file, key, info.Size())
		}
		if cursor.Offset < int64(len(line)) {
			cursor = Cursor{Offset: int64(len(line))}
		}
		parser = parsed
	}
	reader, err := seek(file, cursor.Offset)
	if err != nil {
		return err
	}
	offset := cursor.Offset
	checkpoint := cursor
	for offset < info.Size() {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		line, err := readLine(reader)
		if errors.Is(err, io.EOF) {
			break
		}
		if err == ParseFailed {
			return t.block(ctx, file, key, info.Size())
		}
		if err != nil {
			return Unreadable
		}
		offset += int64(len(line))
		if offset > info.Size() {
			break
		}
		if checkpoint.DiscardPartial {
			checkpoint = Cursor{Offset: offset}
			continue
		}
		records, err := parser.read(line)
		if err != nil {
			return t.block(ctx, file, key, offset)
		}
		if len(records) > 0 {
			if err := emit(ctx, records); err != nil {
				return err
			}
		}
		if !parser.pending() {
			checkpoint = Cursor{Offset: offset}
		}
	}
	return t.save(ctx, file, key, checkpoint)
}

func (t *Tailer) block(ctx context.Context, file *os.File, key string, offset int64) error {
	if err := t.save(ctx, file, key, Cursor{Offset: offset, Blocked: true}); err != nil {
		return err
	}
	return ParseFailed
}

func (t *Tailer) save(ctx context.Context, file *os.File, key string, cursor Cursor) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	anchor, err := fingerprint(file, cursor.Offset)
	if err != nil {
		return err
	}
	cursor.Anchor = anchor
	if err := t.store.Save(ctx, key, cursor); err != nil {
		return cursorFailure(ctx)
	}
	return nil
}

func cursorFailure(ctx context.Context) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return Unreadable
}
