package nowledge

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"arion.local/core/domain"
	"arion.local/core/domain/ports"
	"arion.local/desktop/infrastructure/memorygateway/internal/gateway"
)

// Library ingestion can create another revision for identical name and bytes.
// Commit the receipt before asking for extraction so a retry resumes that step.
func (g *Gateway) ingest(ctx context.Context, target ports.MemoryTarget, conn Connection, record domain.Evidence) error {
	if g.bindings == nil {
		return ports.MemoryCodeHealth
	}
	select {
	case g.gate <- struct{}{}:
		defer func() { <-g.gate }()
	case <-ctx.Done():
		return ctx.Err()
	}
	id, retry, queued, err := g.bindings.BeginSource(ctx, target, record.SourceID)
	if err != nil {
		return bindingError(ctx)
	}
	if queued {
		return ctx.Err()
	}
	// Choose the exact filename ourselves rather than relying on server sanitization.
	name := fmt.Sprintf("arion-%x.md", sha256.Sum256([]byte(record.SourceID)))
	if retry && id == "" {
		id, queued, err = g.reconcile(ctx, conn, name, record.Text)
		if err != nil {
			return err
		}
	}
	if id == "" {
		input := struct {
			Name    string `json:"name"`
			Content string `json:"content"`
			Space   string `json:"space_id"`
		}{name, record.Text, g.space}
		var result struct {
			ID    string `json:"source_id"`
			Name  string `json:"original_name"`
			State string `json:"lifecycle_state"`
		}
		if err := gateway.Request(ctx, g.client, conn, http.MethodPost, "/sources/ingest/content", input, &result, http.StatusOK, false); err != nil {
			return err
		}
		if result.Name != name {
			return ports.MemoryCodeHealth
		}
		id, queued = result.ID, result.State == "extracted"
	}
	if strings.TrimSpace(id) == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\") {
		return ports.MemoryCodeHealth
	}
	if err := g.bindings.SaveSource(ctx, target, record.SourceID, id, queued); err != nil {
		return bindingError(ctx)
	}
	if queued {
		return ctx.Err()
	}
	path := "/sources/" + url.PathEscape(id) + "/extract?space_id=" + url.QueryEscape(g.space)
	var task struct {
		Status string
		ID     string `json:"source_id"`
	}
	if err := gateway.Request(ctx, g.client, conn, http.MethodPost, path, nil, &task, http.StatusAccepted, false); err != nil {
		return err
	}
	if task.ID != id || (task.Status != "queued" && task.Status != "already_queued") {
		return ports.MemoryCodeHealth
	}
	if err := g.bindings.SaveSource(ctx, target, record.SourceID, id, true); err != nil {
		return bindingError(ctx)
	}
	return ctx.Err()
}

// Only an ambiguous upload needs reconciliation. Search indexes can lag behind
// ingestion. Check authoritative Library pages in the requested space instead.
// Fail closed on an incomplete page or a changing result count.
func (g *Gateway) reconcile(ctx context.Context, conn Connection, name, content string) (string, bool, error) {
	const pageSize = 50
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(content)))
	total := -1
	for offset := 0; ; {
		path := fmt.Sprintf("/sources?space_id=%s&limit=%d&offset=%d", url.QueryEscape(g.space), pageSize, offset)
		var page struct {
			Total   *int
			Sources []struct {
				ID     string
				Space  string `json:"space_id"`
				Name   string `json:"original_name"`
				SHA256 string `json:"sha256"`
				State  string `json:"lifecycle_state"`
			}
		}
		if err := gateway.Request(ctx, g.client, conn, http.MethodGet, path, nil, &page, http.StatusOK, false); err != nil {
			return "", false, err
		}
		if page.Total == nil || page.Sources == nil || *page.Total < offset+len(page.Sources) || (total >= 0 && total != *page.Total) {
			return "", false, ports.MemoryCodeHealth
		}
		total = *page.Total
		for _, source := range page.Sources {
			if source.Space != g.space || source.ID == "" || source.Name == "" {
				return "", false, ports.MemoryCodeHealth
			}
			if source.Name == name {
				if source.SHA256 != digest {
					return "", false, ports.MemoryCaptureConflict{}
				}
				return source.ID, source.State == "extracted", nil
			}
		}
		offset += len(page.Sources)
		if offset == total {
			return "", false, nil
		}
		if len(page.Sources) == 0 {
			return "", false, ports.MemoryCodeHealth
		}
	}
}
