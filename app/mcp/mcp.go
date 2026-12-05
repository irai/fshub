// Package mcp is a small Model Context Protocol server: tools only, on the
// Streamable HTTP transport. A client POSTs a JSON-RPC 2.0 message and gets
// one JSON answer; the server sends nothing on its own, so there is no
// event stream and no session. That is enough for code agents (Claude Code,
// IDEs) to call tools, and it keeps the module free of a dependency.
//
// Spec: https://modelcontextprotocol.io/specification (2025-06-18 and later;
// 2025-03-26 clients, which may send batches, work too).
package mcp

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// Versions are the protocol versions the server speaks, newest first.
var Versions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

// maxBody bounds a request.
const maxBody = 1 << 20

// Tool is one tool the server offers.
type Tool struct {
	Name        string
	Title       string
	Description string
	// Input is the JSON schema of the arguments (an object schema).
	Input map[string]any
	// ReadOnly tells the client the tool changes nothing (readOnlyHint), so
	// it may run it without asking.
	ReadOnly bool
	// Call runs the tool. args is the arguments object ("{}" when none). An
	// error becomes a tool result with isError set, which the agent reads.
	Call func(ctx context.Context, args json.RawMessage) ([]Content, error)
}

// Content is one item of a tool result.
type Content struct {
	Type     string `json:"type"` // text or image
	Text     string `json:"text,omitempty"`
	Data     string `json:"data,omitempty"` // base64, for an image
	MimeType string `json:"mimeType,omitempty"`
}

// Text is a text result.
func Text(s string) Content { return Content{Type: "text", Text: s} }

// JSON is v as indented JSON text.
func JSON(v any) Content {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return Text("mcp: " + err.Error())
	}
	return Text(string(b))
}

// PNG is an image result.
func PNG(b []byte) Content {
	return Content{Type: "image", Data: base64.StdEncoding.EncodeToString(b), MimeType: "image/png"}
}

// Server is an MCP server. Add tools before it serves.
type Server struct {
	Name, Version string
	// Instructions are sent at initialize: how to use the tools together.
	Instructions string
	tools        []Tool
}

// Add adds a tool.
func (s *Server) Add(t Tool) { s.tools = append(s.tools, t) }

// JSON-RPC error codes.
const (
	codeParse          = -32700
	codeInvalidRequest = -32600
	codeNoMethod       = -32601
	codeInvalidParams  = -32602
)

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type message struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// ServeHTTP implements the Streamable HTTP transport, answering every POST
// with application/json.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !originOK(r) {
		// a web page in the user's browser must not drive the simulator
		// (DNS rebinding); the spec asks servers to check Origin
		http.Error(w, "mcp: origin not allowed", http.StatusForbidden)
		return
	}
	if r.Method != http.MethodPost {
		// no server-to-client stream (GET) and no sessions to end (DELETE)
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "mcp: POST only", http.StatusMethodNotAllowed)
		return
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBody+1))
	if err != nil || len(body) > maxBody {
		http.Error(w, "mcp: request too large", http.StatusRequestEntityTooLarge)
		return
	}
	body = bytes.TrimSpace(body)
	var out any
	if len(body) > 0 && body[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(body, &batch); err != nil || len(batch) == 0 {
			writeJSON(w, errorMsg(nil, codeParse, "mcp: bad JSON"))
			return
		}
		var answers []*message
		for _, m := range batch {
			if a := s.handle(r.Context(), m); a != nil {
				answers = append(answers, a)
			}
		}
		if len(answers) > 0 {
			out = answers
		}
	} else if a := s.handle(r.Context(), body); a != nil {
		out = a
	}
	if out == nil { // notifications and responses only
		w.WriteHeader(http.StatusAccepted)
		return
	}
	writeJSON(w, out)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func errorMsg(id json.RawMessage, code int, msg string) *message {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return &message{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: code, Message: msg}}
}

// handle answers one message, or returns nil for a notification or a
// response.
func (s *Server) handle(ctx context.Context, raw []byte) *message {
	var m message
	if err := json.Unmarshal(raw, &m); err != nil {
		return errorMsg(nil, codeParse, "mcp: bad JSON")
	}
	if m.Method == "" { // a response to a request we never send
		return nil
	}
	if len(m.ID) == 0 || string(m.ID) == "null" { // a notification
		return nil
	}
	if m.JSONRPC != "2.0" {
		return errorMsg(m.ID, codeInvalidRequest, "mcp: jsonrpc must be 2.0")
	}
	res, err := s.call(ctx, m.Method, m.Params)
	if err != nil {
		var re *rpcError
		if !errors.As(err, &re) {
			re = &rpcError{Code: codeInvalidParams, Message: err.Error()}
		}
		return &message{JSONRPC: "2.0", ID: m.ID, Error: re}
	}
	return &message{JSONRPC: "2.0", ID: m.ID, Result: res}
}

func (e *rpcError) Error() string { return e.Message }

func (s *Server) call(ctx context.Context, method string, params json.RawMessage) (any, error) {
	switch method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(params, &p)
		v := Versions[0]
		if slices.Contains(Versions, p.ProtocolVersion) {
			v = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": v,
			"capabilities":    map[string]any{"tools": map[string]any{"listChanged": false}},
			"serverInfo":      map[string]any{"name": s.Name, "version": s.Version},
			"instructions":    s.Instructions,
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		var list []map[string]any
		for _, t := range s.tools {
			d := map[string]any{"name": t.Name, "description": t.Description, "inputSchema": t.Input}
			if t.Title != "" {
				d["title"] = t.Title
			}
			if t.ReadOnly {
				d["annotations"] = map[string]any{"readOnlyHint": true}
			}
			list = append(list, d)
		}
		return map[string]any{"tools": list}, nil
	case "tools/call":
		var p struct {
			Name      string          `json:"name"`
			Arguments json.RawMessage `json:"arguments"`
		}
		if err := json.Unmarshal(params, &p); err != nil {
			return nil, &rpcError{Code: codeInvalidParams, Message: "mcp: bad tools/call params"}
		}
		i := slices.IndexFunc(s.tools, func(t Tool) bool { return t.Name == p.Name })
		if i < 0 {
			return nil, &rpcError{Code: codeInvalidParams, Message: "mcp: unknown tool " + p.Name}
		}
		args := p.Arguments
		if len(args) == 0 || string(args) == "null" {
			args = json.RawMessage("{}")
		}
		content, err := s.tools[i].Call(ctx, args)
		if err != nil {
			return map[string]any{"content": []Content{Text(err.Error())}, "isError": true}, nil
		}
		if content == nil {
			content = []Content{}
		}
		return map[string]any{"content": content}, nil
	}
	return nil, &rpcError{Code: codeNoMethod, Message: "mcp: no method " + method}
}

// originOK allows requests without an Origin (agents, curl) and those from
// a page on this host or on the server's own address.
func originOK(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	if err != nil {
		return false
	}
	h := u.Hostname()
	if h == "localhost" || strings.HasSuffix(h, ".localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil && ip.IsLoopback() {
		return true
	}
	own := r.Host
	if hh, _, err := net.SplitHostPort(own); err == nil {
		own = hh
	}
	return strings.EqualFold(h, own)
}
