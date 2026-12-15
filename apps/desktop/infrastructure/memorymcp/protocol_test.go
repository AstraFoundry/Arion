package memorymcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"arion.local/core/application"
)

type fakeCaller struct {
	calls []Call
	err   error
	text  string
}

func (f *fakeCaller) Call(_ context.Context, call Call) (any, error) {
	f.calls = append(f.calls, call)
	if f.err != nil {
		return nil, f.err
	}
	return []application.MCPRecord{{SourceID: "one", Text: f.text}}, nil
}

func TestMCPRequestResponseOverPipe(t *testing.T) {
	clientRead, serverWrite := io.Pipe()
	serverRead, clientWrite := io.Pipe()
	fake := &fakeCaller{text: "[redacted:token]"}
	done := make(chan error, 1)
	go func() {
		done <- ServeStdio(context.Background(), serverRead, serverWrite, fake)
	}()
	client := bufio.NewReader(clientRead)
	round := func(method string, params any) rpcResponse {
		t.Helper()
		body, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := clientWrite.Write(append(body, '\n')); err != nil {
			t.Fatal(err)
		}
		line, err := client.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var response rpcResponse
		if json.Unmarshal(line, &response) != nil || response.Error != nil {
			t.Fatalf("%s: %s", method, line)
		}
		return response
	}
	init := round("initialize", map[string]any{})
	if body := jsonText(t, init.Result); !strings.Contains(body, "2024-11-05") {
		t.Fatalf("initialize %s", body)
	}
	listed := round("tools/list", map[string]any{})
	raw := jsonText(t, listed.Result)
	if !strings.Contains(raw, "search_evidence") || !strings.Contains(raw, "\"recall\"") || strings.Contains(raw, "delete") || strings.Contains(raw, "write") {
		t.Fatalf("tools %s", raw)
	}
	search := round("tools/call", map[string]any{"name": "search_evidence", "arguments": map[string]string{"query": "term", "app_id": "editor"}})
	if !strings.Contains(resultText(t, search), "[redacted:token]") || len(fake.calls) != 1 || fake.calls[0].Name != "search_evidence" || fake.calls[0].AppID != "editor" {
		t.Fatalf("search %#v %s", fake.calls, resultText(t, search))
	}
	recall := round("tools/call", map[string]any{"name": "recall", "arguments": map[string]string{"query": "term", "target": "nowledge"}})
	if resultText(t, recall) == "" || fake.calls[1].Target != "nowledge" {
		t.Fatalf("recall %#v", fake.calls)
	}
	denied := round("tools/call", map[string]any{"name": "delete_evidence", "arguments": map[string]string{"query": "term"}})
	if !strings.Contains(resultText(t, denied), "NOT_FOUND") || len(fake.calls) != 2 {
		t.Fatalf("write tool was accepted: %s calls %d", resultText(t, denied), len(fake.calls))
	}
	fake.err = application.ErrPortalOff
	off := round("tools/call", map[string]any{"name": "search_evidence", "arguments": map[string]string{"query": "term"}})
	if !strings.Contains(resultText(t, off), "OFF") || strings.Contains(resultText(t, off), "secret") {
		t.Fatalf("portal off: %s", resultText(t, off))
	}
	if err := clientWrite.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

func resultText(t *testing.T, response rpcResponse) string {
	t.Helper()
	var result toolResult
	if json.Unmarshal([]byte(jsonText(t, response.Result)), &result) != nil || len(result.Content) != 1 {
		t.Fatalf("tool result %s", jsonText(t, response.Result))
	}
	return result.Content[0].Text
}

func jsonText(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
