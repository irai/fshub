package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func testServer() *Server {
	s := &Server{Name: "test", Version: "1", Instructions: "use echo"}
	s.Add(Tool{Name: "echo", Description: "echo", ReadOnly: true,
		Input: map[string]any{"type": "object"},
		Call: func(_ context.Context, args json.RawMessage) ([]Content, error) {
			var a struct{ Text string }
			json.Unmarshal(args, &a)
			if a.Text == "" {
				return nil, errors.New("no text")
			}
			return []Content{Text(a.Text)}, nil
		}})
	return s
}

func do(t *testing.T, s *Server, method, body string, hdr ...string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, "http://localhost:8600/mcp", strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	for i := 0; i+1 < len(hdr); i += 2 {
		r.Header.Set(hdr[i], hdr[i+1])
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

type reply struct {
	ID     json.RawMessage `json:"id"`
	Result map[string]any  `json:"result"`
	Error  *rpcError       `json:"error"`
}

func decode(t *testing.T, w *httptest.ResponseRecorder) reply {
	t.Helper()
	if w.Code != http.StatusOK || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, type %q: %s", w.Code, w.Header().Get("Content-Type"), w.Body)
	}
	var r reply
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatalf("%v: %s", err, w.Body)
	}
	return r
}

// A client initializes, lists the tools and calls one; a tool error comes
// back as a result with isError, an unknown method as a JSON-RPC error.
func TestProtocol(t *testing.T) {
	s := testServer()
	r := decode(t, do(t, s, http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"0"}}}`))
	if r.Result["protocolVersion"] != "2025-06-18" || r.Result["instructions"] != "use echo" {
		t.Fatalf("initialize: %+v", r.Result)
	}
	r = decode(t, do(t, s, http.MethodPost, `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"1999-01-01"}}`))
	if r.Result["protocolVersion"] != Versions[0] {
		t.Fatalf("unknown version answered with %v", r.Result["protocolVersion"])
	}
	if w := do(t, s, http.MethodPost, `{"jsonrpc":"2.0","method":"notifications/initialized"}`); w.Code != http.StatusAccepted || w.Body.Len() != 0 {
		t.Fatalf("notification: %d %s", w.Code, w.Body)
	}
	r = decode(t, do(t, s, http.MethodPost, `{"jsonrpc":"2.0","id":"a","method":"tools/list"}`))
	tools := r.Result["tools"].([]any)
	tool := tools[0].(map[string]any)
	if string(r.ID) != `"a"` || len(tools) != 1 || tool["name"] != "echo" || tool["annotations"].(map[string]any)["readOnlyHint"] != true {
		t.Fatalf("tools/list: %s %+v", r.ID, r.Result)
	}
	r = decode(t, do(t, s, http.MethodPost, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"echo","arguments":{"text":"hi"}}}`))
	c := r.Result["content"].([]any)[0].(map[string]any)
	if c["type"] != "text" || c["text"] != "hi" || r.Result["isError"] != nil {
		t.Fatalf("call: %+v", r.Result)
	}
	r = decode(t, do(t, s, http.MethodPost, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo"}}`))
	if r.Result["isError"] != true || r.Result["content"].([]any)[0].(map[string]any)["text"] != "no text" {
		t.Fatalf("tool error: %+v", r.Result)
	}
	if r = decode(t, do(t, s, http.MethodPost, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"nosuch"}}`)); r.Error == nil || r.Error.Code != codeInvalidParams {
		t.Fatalf("unknown tool: %+v", r)
	}
	if r = decode(t, do(t, s, http.MethodPost, `{"jsonrpc":"2.0","id":5,"method":"resources/list"}`)); r.Error == nil || r.Error.Code != codeNoMethod {
		t.Fatalf("unknown method: %+v", r)
	}
	if r = decode(t, do(t, s, http.MethodPost, `{not json`)); r.Error == nil || r.Error.Code != codeParse {
		t.Fatalf("bad JSON: %+v", r)
	}
}

// A 2025-03-26 client may batch: each request gets its answer, a
// notification none.
func TestBatch(t *testing.T) {
	w := do(t, testServer(), http.MethodPost, `[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":2,"method":"ping"}]`)
	var rs []reply
	if err := json.Unmarshal(w.Body.Bytes(), &rs); err != nil || len(rs) != 2 || string(rs[1].ID) != "2" {
		t.Fatalf("batch: %v %s", err, w.Body)
	}
}

// There is no event stream (GET) and no session (DELETE), and a page from
// another site can't call the tools.
func TestTransportLimits(t *testing.T) {
	s := testServer()
	for _, m := range []string{http.MethodGet, http.MethodDelete} {
		if w := do(t, s, m, ""); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", m, w.Code)
		}
	}
	ping := `{"jsonrpc":"2.0","id":1,"method":"ping"}`
	if w := do(t, s, http.MethodPost, ping, "Origin", "https://evil.example"); w.Code != http.StatusForbidden {
		t.Errorf("foreign origin: %d", w.Code)
	}
	for _, o := range []string{"http://localhost:3000", "http://127.0.0.1", "http://localhost:8600"} {
		if w := do(t, s, http.MethodPost, ping, "Origin", o); w.Code != http.StatusOK {
			t.Errorf("origin %s: %d", o, w.Code)
		}
	}
}
