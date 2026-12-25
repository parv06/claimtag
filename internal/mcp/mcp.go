// Package mcp is a small Model Context Protocol server over standard input
// and output. It lets an AI tool ask what the vault holds and how to use it.
//
// No tool returns an original, and none changes the vault.
package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"

	"claimtag/internal/vault"
)

// Backend is what the server needs from the vault service.
type Backend interface {
	List() ([]vault.Meta, error)
	Status() (Status, error)
}

// Status is the state of the vault, as shown to a model.
type Status struct {
	Version  string `json:"version"`
	Running  bool   `json:"running"`
	Locked   bool   `json:"locked"`
	Secrets  int    `json:"secrets"`
	Broker   string `json:"broker,omitempty"`
	PGBroker string `json:"pg_broker,omitempty"`
}

const defaultProtocol = "2025-06-18"

var knownProtocols = map[string]bool{"2024-11-05": true, "2025-03-26": true, "2025-06-18": true, "2025-11-25": true}

type request struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type response struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

type tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
	Annotations map[string]any `json:"annotations,omitempty"`
}

var readOnly = map[string]any{"readOnlyHint": true, "destructiveHint": false, "openWorldHint": false}

var tools = []tool{
	{
		Name:        "claimtag_list_secrets",
		Description: "List the secrets the claimtag vault protects: name, mask, and where the broker may send each one. Never returns a real value. Use it to find the mask to write into a config file, or to see which APIs can be called through the broker.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		Annotations: readOnly,
	},
	{
		Name:        "claimtag_how_to_call",
		Description: "Explain how to call an API with a protected secret without ever holding it: the broker URL to use, the header to put the mask in, and the methods and paths that are allowed. Give the secret's name.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{
			"name": map[string]any{"type": "string", "description": "Name of the secret, as shown by claimtag_list_secrets"}},
			"required": []string{"name"}, "additionalProperties": false},
		Annotations: readOnly,
	},
	{
		Name:        "claimtag_status",
		Description: "Show whether the claimtag vault is running and unlocked, how many secrets it protects, and the broker's address.",
		InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
		Annotations: readOnly,
	},
}

// Serve answers requests from in on out until in ends.
func Serve(in io.Reader, out io.Writer, b Backend, version string) error {
	sc := bufio.NewScanner(in)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	enc := json.NewEncoder(out)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var req request
		if err := json.Unmarshal([]byte(line), &req); err != nil {
			enc.Encode(response{JSONRPC: "2.0", ID: json.RawMessage("null"), Error: &rpcError{-32700, "parse error"}})
			continue
		}
		result, rerr := handle(&req, b, version)
		if len(req.ID) == 0 {
			continue // a notification gets no answer
		}
		resp := response{JSONRPC: "2.0", ID: req.ID, Result: result, Error: rerr}
		if err := enc.Encode(resp); err != nil {
			return err
		}
	}
	return sc.Err()
}

func handle(req *request, b Backend, version string) (any, *rpcError) {
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		json.Unmarshal(req.Params, &p)
		proto := defaultProtocol
		if knownProtocols[p.ProtocolVersion] {
			proto = p.ProtocolVersion
		}
		return map[string]any{
			"protocolVersion": proto,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "claimtag", "version": version},
			"instructions":    "claimtag keeps real secrets out of this session. Strings starting with ctag_ are masks; originals are never available here. Use claimtag_how_to_call to reach an API through the broker.",
		}, nil
	case "ping":
		return map[string]any{}, nil
	case "tools/list":
		return map[string]any{"tools": tools}, nil
	case "tools/call":
		var p struct {
			Name      string `json:"name"`
			Arguments struct {
				Name string `json:"name"`
			} `json:"arguments"`
		}
		if err := json.Unmarshal(req.Params, &p); err != nil {
			return nil, &rpcError{-32602, "invalid params"}
		}
		text, isErr, known := call(p.Name, p.Arguments.Name, b)
		if !known {
			return nil, &rpcError{-32602, "unknown tool: " + p.Name}
		}
		return map[string]any{"content": []map[string]any{{"type": "text", "text": text}}, "isError": isErr}, nil
	}
	if strings.HasPrefix(req.Method, "notifications/") {
		return nil, nil
	}
	return nil, &rpcError{-32601, "method not found: " + req.Method}
}

const notAvailable = "The claimtag vault is not running or is locked. Ask the user to run 'claimtagd' and 'claimtag unlock'. Masks in files stay valid."

func call(name, arg string, b Backend) (text string, isError, known bool) {
	switch name {
	case "claimtag_status":
		st, err := b.Status()
		if err != nil || !st.Running {
			return "claimtag: the vault service is not running. Masking of prompts and tool output is off; protected paths are still refused.", false, true
		}
		state := "unlocked"
		if st.Locked {
			state = "locked (masking is off until the user runs 'claimtag unlock')"
		}
		out := fmt.Sprintf("claimtag %s: vault %s, %d secret(s) protected.", st.Version, state, st.Secrets)
		if st.Broker != "" {
			out += " Broker: http://" + st.Broker
		}
		return out, false, true

	case "claimtag_list_secrets":
		list, err := b.List()
		if err != nil {
			return notAvailable, true, true
		}
		if len(list) == 0 {
			return "The vault holds no secrets yet. The user adds one with 'claimtag add NAME'.", false, true
		}
		sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
		var sb strings.Builder
		sb.WriteString("Secrets in the claimtag vault. The mask is what belongs in files, commands and prompts; the original is never available.\n\n")
		for _, m := range list {
			fmt.Fprintf(&sb, "- %s\n  mask: %s\n", m.Name, m.Mask)
			if m.ShapeMask != "" {
				fmt.Fprintf(&sb, "  same-shape mask: %s\n", m.ShapeMask)
			}
			if m.Binding != nil {
				fmt.Fprintf(&sb, "  usable through the broker: alias %q, %s://%s%s, methods %s\n", m.Binding.Alias, m.Binding.Scheme,
					m.Binding.Host, m.Binding.PathPrefix, strings.Join(m.Binding.Methods, ", "))
			} else {
				sb.WriteString("  no binding: it cannot be used through the broker\n")
			}
		}
		return sb.String(), false, true

	case "claimtag_how_to_call":
		list, err := b.List()
		if err != nil {
			return notAvailable, true, true
		}
		for _, m := range list {
			if m.Name != arg {
				continue
			}
			if m.Binding == nil {
				return fmt.Sprintf("%s has no binding, so the broker will not send it anywhere. The user can add one with 'claimtag bind %s --alias ... --host ... --path ... --header ...'.", m.Name, m.Name), false, true
			}
			st, _ := b.Status()
			if m.Binding.Scheme == "postgres" {
				if st.PGBroker == "" {
					return "The PostgreSQL broker is not running. Ask the user to start 'claimtagd'.", true, true
				}
				return fmt.Sprintf(`To use %s without holding it, connect to PostgreSQL at %s in place of %s and give the mask as the password:

  Password: %s

The broker logs in to %s with the original and passes the connection on. A connection to another database or user than the binding allows is refused. A program started with "claimtag run -- <command>" finds the address in CLAIMTAG_PGHOST and CLAIMTAG_PGPORT.`,
					m.Name, st.PGBroker, m.Binding.Host, m.Mask, m.Binding.Host), false, true
			}
			if st.Broker == "" {
				return "The broker is not running. Ask the user to start 'claimtagd'.", true, true
			}
			bd := m.Binding
			value := m.Mask
			if bd.HeaderScheme != "" {
				value = bd.HeaderScheme + " " + m.Mask
			}
			return fmt.Sprintf(`To use %s without holding it:

  URL:     http://%s/%s%s...   (in place of %s://%s%s...)
  Header:  %s: %s
  Methods: %s

The broker puts the original in and forwards the request to %s only. Requests outside that host, path or method are refused. A program started with "claimtag run -- <command>" finds the base URL in the variable CLAIMTAG_URL_%s.`,
				m.Name, st.Broker, bd.Alias, bd.PathPrefix, bd.Scheme, bd.Host, bd.PathPrefix, bd.Header, value,
				strings.Join(bd.Methods, ", "), bd.Host, strings.ToUpper(strings.ReplaceAll(bd.Alias, "-", "_"))), false, true
		}
		return fmt.Sprintf("No secret named %q. Use claimtag_list_secrets to see the names.", arg), true, true
	}
	return "", false, false
}
