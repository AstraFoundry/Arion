package memorymcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"time"
)

const appTimeout = 15 * time.Second

// Serve accepts private read requests until ctx is cancelled. It opens no TCP port.
func Serve(ctx context.Context, ln net.Listener, caller Caller) error {
	closed := make(chan error, 1)
	go func() {
		<-ctx.Done()
		closed <- ln.Close()
	}()
	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				err = <-closed
				if err != nil && !errors.Is(err, net.ErrClosed) {
					return err
				}
				return nil
			}
			if closeErr := ln.Close(); closeErr != nil && !errors.Is(closeErr, net.ErrClosed) {
				return errors.Join(err, closeErr)
			}
			return err
		}
		go serveConn(ctx, conn, caller)
	}
}

func serveConn(ctx context.Context, conn net.Conn, caller Caller) {
	defer conn.Close()
	deadline := time.Now().Add(appTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return
	}
	var request appRequest
	if json.NewDecoder(bufio.NewReaderSize(conn, 64*1024)).Decode(&request) != nil {
		if err := writeApp(conn, appResponse{ID: request.ID, Error: "BAD_REQUEST"}); err != nil {
			return
		}
		return
	}
	call, ok := toolCall(request.Method, request.Params)
	if !ok || caller == nil {
		code := "NOT_FOUND"
		if caller == nil {
			code = "IO_FAILED"
		}
		if err := writeApp(conn, appResponse{ID: request.ID, Error: code}); err != nil {
			return
		}
		return
	}
	if !request.Deadline.IsZero() && request.Deadline.Before(deadline) {
		deadline = request.Deadline
	}
	callCtx, cancel := context.WithDeadline(ctx, deadline)
	defer cancel()
	result, err := caller.Call(callCtx, call)
	if err != nil {
		if err := writeApp(conn, appResponse{ID: request.ID, Error: publicCode(err)}); err != nil {
			return
		}
		return
	}
	if err := writeApp(conn, appResponse{ID: request.ID, Result: result}); err != nil {
		return
	}
}

func writeApp(conn net.Conn, response appResponse) error {
	encoded, err := json.Marshal(response)
	if err != nil {
		encoded = []byte(`{"error":"IO_FAILED"}`)
	}
	_, err = conn.Write(append(encoded, '\n'))
	return err
}

// SocketCaller forwards read tools to the running app.
func SocketCaller(path string) Caller { return socketCaller{path: path} }

type socketCaller struct{ path string }

func (c socketCaller) Call(ctx context.Context, call Call) (any, error) {
	ctx, cancel := context.WithTimeout(ctx, appTimeout)
	defer cancel()
	conn, err := dialContext(ctx, c.path)
	if err != nil {
		return nil, errors.New("UNREACHABLE")
	}
	defer conn.Close()
	deadline := time.Now().Add(appTimeout)
	if ctxDeadline, ok := ctx.Deadline(); ok && ctxDeadline.Before(deadline) {
		deadline = ctxDeadline
	}
	if err := conn.SetDeadline(deadline); err != nil {
		return nil, errors.New("IO_FAILED")
	}
	body, err := json.Marshal(appRequest{Deadline: deadline, ID: json.RawMessage(`1`), Method: call.Name, Params: toolArgs{
		Query: call.Query, AppID: call.AppID, Host: call.Host, Repository: call.Repository, Target: call.Target,
	}})
	if err != nil {
		return nil, errors.New("IO_FAILED")
	}
	if _, err := conn.Write(append(body, '\n')); err != nil {
		return nil, errors.New("UNREACHABLE")
	}
	var response appResponse
	if json.NewDecoder(conn).Decode(&response) != nil {
		return nil, errors.New("IO_FAILED")
	}
	if response.Error != "" {
		if publicCode(errors.New(response.Error)) != response.Error {
			return nil, errors.New("IO_FAILED")
		}
		return nil, errors.New(response.Error)
	}
	return response.Result, nil
}

type appRequest struct {
	Deadline time.Time       `json:"deadline,omitzero"`
	ID       json.RawMessage `json:"id"`
	Method   string          `json:"method"`
	Params   toolArgs        `json:"params"`
}

type appResponse struct {
	ID     json.RawMessage `json:"id"`
	Result any             `json:"result,omitempty"`
	Error  string          `json:"error,omitempty"`
}
