// Package memorymcp is the read-only MCP server for local agent clients.
// It speaks JSON-RPC over stdio and never exposes a write tool.
package memorymcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"

	"arion.local/core/application"
)

const maxMessage = 1 << 20

// Call is one read tool invocation.
type Call struct {
	Name       string
	Query      string
	AppID      string
	Host       string
	Repository string
	Target     string
}

// Caller performs a read. It must not write evidence.
type Caller interface {
	Call(context.Context, Call) (any, error)
}

// ServeStdio answers MCP JSON-RPC on in until EOF. Responses use the same
// framing as the request: one JSON line, or a Content-Length header.
func ServeStdio(ctx context.Context, in io.Reader, out io.Writer, caller Caller) error {
	reader := bufio.NewReaderSize(in, 64*1024)
	writer := bufio.NewWriter(out)
	for {
		body, lsp, err := readMessage(reader)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		response, ok := dispatch(ctx, body, caller)
		if !ok {
			continue
		}
		raw, err := json.Marshal(response)
		if err != nil {
			return err
		}
		if err := writeMessage(writer, raw, lsp); err != nil {
			return err
		}
	}
}

func dispatch(ctx context.Context, body []byte, caller Caller) (rpcResponse, bool) {
	var msg rpcRequest
	if json.Unmarshal(body, &msg) != nil || msg.JSONRPC != "2.0" || msg.Method == "" {
		return rpcResponse{JSONRPC: "2.0", ID: msg.ID, Error: &rpcError{Code: -32600, Message: "BAD_REQUEST"}}, hasID(body)
	}
	if !hasID(body) {
		return rpcResponse{}, false
	}
	result, err := method(ctx, msg, caller)
	if err != nil {
		return rpcResponse{JSONRPC: "2.0", ID: msg.ID, Error: err}, true
	}
	return rpcResponse{JSONRPC: "2.0", ID: msg.ID, Result: result}, true
}

func method(ctx context.Context, msg rpcRequest, caller Caller) (any, *rpcError) {
	switch msg.Method {
	case "initialize":
		return map[string]any{
			"protocolVersion": "2024-11-05",
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "arion", "version": "0"},
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": tools()}, nil
	case "tools/call":
		return callTool(ctx, msg.Params, caller)
	default:
		return nil, &rpcError{Code: -32601, Message: "NOT_FOUND"}
	}
}

func callTool(ctx context.Context, params json.RawMessage, caller Caller) (any, *rpcError) {
	var request struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if json.Unmarshal(params, &request) != nil {
		return nil, &rpcError{Code: -32602, Message: "BAD_REQUEST"}
	}
	var args toolArgs
	if len(request.Arguments) > 0 && json.Unmarshal(request.Arguments, &args) != nil {
		return nil, &rpcError{Code: -32602, Message: "BAD_REQUEST"}
	}
	call, ok := toolCall(request.Name, args)
	if !ok {
		return toolPayload(nil, errors.New("NOT_FOUND")), nil
	}
	if caller == nil {
		return toolPayload(nil, errors.New("IO_FAILED")), nil
	}
	result, err := caller.Call(ctx, call)
	return toolPayload(result, err), nil
}

func toolCall(name string, args toolArgs) (Call, bool) {
	switch name {
	case "search_evidence", "recall":
		return Call{Name: name, Query: args.Query, AppID: args.AppID, Host: args.Host, Repository: args.Repository, Target: args.Target}, true
	default:
		return Call{}, false
	}
}

func toolPayload(result any, err error) toolResult {
	if err != nil {
		return toolResult{IsError: true, Content: []toolText{{Type: "text", Text: publicCode(err)}}}
	}
	raw, err := json.Marshal(result)
	if err != nil {
		return toolResult{IsError: true, Content: []toolText{{Type: "text", Text: "IO_FAILED"}}}
	}
	return toolResult{Content: []toolText{{Type: "text", Text: string(raw)}}}
}

func publicCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "CANCELLED"
	case errors.Is(err, context.DeadlineExceeded):
		return "TIMEOUT"
	case errors.Is(err, application.ErrPortalOff):
		return "OFF"
	case errors.Is(err, application.ErrMCPRequest):
		return "BAD_REQUEST"
	}
	switch err.Error() {
	case "OFF", "BAD_REQUEST", "NOT_FOUND", "UNREACHABLE", "REJECTED", "TIMEOUT", "CANCELLED", "IO_FAILED",
		"ADDRESS", "STORE_IO", "STORE_KEY", "STORE_CORRUPT", "SECURE_STORE", "PAYLOAD_REJECTED", "HEALTH":
		return err.Error()
	default:
		return "IO_FAILED"
	}
}

func hasID(body []byte) bool {
	var probe struct {
		ID json.RawMessage `json:"id"`
	}
	if json.Unmarshal(body, &probe) != nil || len(probe.ID) == 0 || string(probe.ID) == "null" {
		return false
	}
	return true
}

func readMessage(r *bufio.Reader) ([]byte, bool, error) {
	line, err := r.ReadBytes('\n')
	if err != nil {
		return nil, false, err
	}
	trimmed := bytes.TrimSpace(line)
	if bytes.HasPrefix(trimmed, []byte("{")) {
		if len(trimmed) > maxMessage {
			return nil, false, errors.New("IO_FAILED")
		}
		return trimmed, false, nil
	}
	length := -1
	for {
		header := bytes.TrimSpace(line)
		if len(header) == 0 {
			break
		}
		if bytes.HasPrefix(bytes.ToLower(header), []byte("content-length:")) {
			n, conv := strconv.Atoi(strings.TrimSpace(string(header[len("content-length:"):])))
			if conv != nil || n < 0 || n > maxMessage {
				return nil, true, errors.New("BAD_REQUEST")
			}
			length = n
		}
		line, err = r.ReadBytes('\n')
		if err != nil {
			return nil, true, err
		}
	}
	if length < 0 {
		return nil, true, errors.New("BAD_REQUEST")
	}
	body := make([]byte, length)
	_, err = io.ReadFull(r, body)
	return body, true, err
}

func writeMessage(w *bufio.Writer, body []byte, lsp bool) error {
	var framed []byte
	if lsp {
		framed = fmt.Appendf(nil, "Content-Length: %d\r\n\r\n%s", len(body), body)
	} else {
		framed = append(append([]byte{}, body...), '\n')
	}
	if _, err := w.Write(framed); err != nil {
		return err
	}
	return w.Flush()
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type toolArgs struct {
	Query      string `json:"query"`
	AppID      string `json:"app_id"`
	Host       string `json:"host"`
	Repository string `json:"repository"`
	Target     string `json:"target"`
}

type toolResult struct {
	Content []toolText `json:"content"`
	IsError bool       `json:"isError,omitempty"`
}

type toolText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}
