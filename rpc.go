package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"
)

var supportedProtocols = map[string]bool{
	"2024-11-05": true,
	"2025-03-26": true,
	"2025-06-18": true,
	"2025-11-25": true,
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type messageWriter struct {
	mu  sync.Mutex
	buf *bufio.Writer
}

func newMessageWriter(w io.Writer) *messageWriter {
	return &messageWriter{buf: bufio.NewWriterSize(w, 1<<16)}
}

func (m *messageWriter) send(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, err := m.buf.Write(b); err != nil {
		return err
	}
	if err := m.buf.WriteByte('\n'); err != nil {
		return err
	}
	return m.buf.Flush()
}

func (s *server) handle(req rpcRequest) *rpcResponse {
	hasID := len(req.ID) > 0 && string(req.ID) != "null"
	reply := func(result any) *rpcResponse {
		if !hasID {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Result: result}
	}
	fail := func(code int, msg string) *rpcResponse {
		if !hasID {
			return nil
		}
		return &rpcResponse{JSONRPC: "2.0", ID: req.ID, Error: &rpcError{Code: code, Message: msg}}
	}

	switch req.Method {
	case "initialize":
		version := fallbackProto
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
			ClientInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"clientInfo"`
		}
		if len(req.Params) > 0 {
			_ = json.Unmarshal(req.Params, &p)
		}
		if supportedProtocols[p.ProtocolVersion] {
			version = p.ProtocolVersion
		}
		fmt.Fprintf(os.Stderr, "arma-wiki: initialize client=%q protocol=%s\n", p.ClientInfo.Name, version)
		return reply(map[string]any{
			"protocolVersion": version,
			"capabilities": map[string]any{
				"tools":       map[string]any{"listChanged": false},
				"logging":     map[string]any{},
				"completions": map[string]any{},
			},
			"serverInfo": map[string]any{
				"name":    serverName,
				"title":   "Arma Wiki",
				"version": serverVersion,
			},
			"instructions": "Offline Bohemia Interactive Community wiki (Arma 3, SQF, Eden editor, modding). Use arma_search to find pages, arma_get_page to read one, arma_list_titles to browse by prefix, and arma_info for archive details.",
		})

	case "notifications/initialized", "initialized", "notifications/cancelled", "notifications/progress":
		return nil

	case "logging/setLevel":
		return reply(map[string]any{})

	case "ping":
		return reply(map[string]any{})

	case "tools/list":
		return reply(map[string]any{"tools": toolDefinitions()})

	case "resources/list":
		return reply(map[string]any{"resources": []any{}})
	case "resources/templates/list":
		return reply(map[string]any{"resourceTemplates": []any{}})
	case "prompts/list":
		return reply(map[string]any{"prompts": []any{}})
	case "completion/complete":
		return reply(map[string]any{"completion": map[string]any{"values": []any{}, "total": 0, "hasMore": false}})
	case "resources/read":
		return fail(-32002, "resource not found: this server serves no resources")
	case "prompts/get":
		return fail(-32602, "unknown prompt: this server serves no prompts")

	case "tools/call":
		if !hasID {
			return nil
		}
		return s.callTool(req, hasID)
	}
	return fail(-32601, "method not found: "+req.Method)
}

func (s *server) serveIO(r io.Reader, w io.Writer) error {
	out := newMessageWriter(w)
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 1<<20), 8<<20)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req rpcRequest
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			if err := out.send(&rpcResponse{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{Code: -32700, Message: "parse error: " + err.Error()}}); err != nil {
				return err
			}
			continue
		}
		resp := s.handleSafe(req)
		if resp == nil {
			continue
		}
		if err := out.send(resp); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *server) handleSafe(req rpcRequest) (resp *rpcResponse) {
	defer func() {
		if r := recover(); r != nil {
			fmt.Fprintf(os.Stderr, "arma-wiki: panic handling %s: %v\n", req.Method, r)
			id := req.ID
			if len(id) == 0 {
				id = json.RawMessage("null")
			}
			resp = &rpcResponse{JSONRPC: "2.0", ID: id, Error: &rpcError{Code: -32603, Message: "internal error"}}
		}
	}()
	return s.handle(req)
}
