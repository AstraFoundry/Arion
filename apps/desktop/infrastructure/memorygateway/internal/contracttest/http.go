// Package contracttest runs HTTP fixtures without binding a network socket.
package contracttest

import (
	"net/http"
	"net/http/httptest"
)

const Endpoint = "http://127.0.0.1"

func Client(handler http.Handler) *http.Client {
	return &http.Client{Transport: transport{handler}}
}

type transport struct {
	handler http.Handler
}

func (t transport) RoundTrip(request *http.Request) (*http.Response, error) {
	if request.Body != nil {
		defer request.Body.Close()
	}
	recorder := httptest.NewRecorder()
	t.handler.ServeHTTP(recorder, request)
	return recorder.Result(), nil
}
