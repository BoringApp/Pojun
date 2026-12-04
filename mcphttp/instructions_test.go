package mcphttp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	actool "github.com/Autumn-27/norma/tool"
)

func TestInitializationInstructions(t *testing.T) {
	guidance, empty := "  SERVICE_GUIDANCE\n保留原文\n", ""
	for _, transport := range []string{"http", "http-sse", "legacy-sse"} {
		for _, fixture := range []struct {
			name         string
			instructions *string
		}{{"present", &guidance}, {"empty", &empty}, {"omitted", nil}} {
			t.Run(transport+"/"+fixture.name, func(t *testing.T) {
				messages := make(chan []byte, 8)
				server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path == "/sse" {
						w.Header().Set("Content-Type", "text/event-stream")
						fmt.Fprint(w, "event: endpoint\ndata: /message\n\n")
						w.(http.Flusher).Flush()
						for {
							select {
							case payload := <-messages:
								fmt.Fprintf(w, "event: message\ndata: %s\n\n", payload)
								w.(http.Flusher).Flush()
							case <-r.Context().Done():
								return
							}
						}
					}
					var req rpcRequest
					if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
						http.Error(w, err.Error(), http.StatusBadRequest)
						return
					}
					if req.ID == 0 {
						w.WriteHeader(http.StatusAccepted)
						return
					}
					var result any
					switch req.Method {
					case "initialize":
						init := map[string]any{"protocolVersion": protocolVersion, "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "fixture", "version": "1"}}
						if transport == "legacy-sse" {
							init["protocolVersion"] = legacySSEProtocolVersion
						}
						if fixture.instructions != nil {
							init["instructions"] = *fixture.instructions
						}
						result = init
					case "tools/list":
						result = map[string]any{"tools": []any{
							map[string]any{"name": "a", "description": "probe a", "inputSchema": map[string]any{"type": "object"}},
							map[string]any{"name": "b", "description": "probe b", "inputSchema": map[string]any{"type": "object"}},
						}}
					default:
						t.Errorf("unexpected method %q", req.Method)
					}
					payload, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result})
					if transport == "legacy-sse" {
						messages <- payload
						w.WriteHeader(http.StatusAccepted)
					} else if transport == "http-sse" {
						w.Header().Set("Content-Type", "text/event-stream")
						fmt.Fprintf(w, "event: message\ndata: %s\n\n", payload)
					} else {
						w.Header().Set("Content-Type", "application/json")
						w.Write(payload)
					}
				}))
				defer server.Close()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				var c *Client
				var err error
				if transport == "legacy-sse" {
					c, err = NewSSE(ctx, "fixture", server.URL+"/sse", nil, false)
				} else {
					c, err = New(ctx, "fixture", server.URL, nil, false)
				}
				if err != nil {
					t.Fatal(err)
				}
				defer c.Close()
				want := ""
				if fixture.instructions != nil {
					want = *fixture.instructions
				}
				if c.Instructions() != want {
					t.Fatalf("instructions changed: %q", c.Instructions())
				}
				tools, err := c.Tools(ctx)
				if err != nil || len(tools) != 2 {
					t.Fatalf("tool discovery failed: %v %+v", err, tools)
				}
				count := 0
				for _, schema := range actool.NewRegistry(tools...).Schemas() {
					count += strings.Count(schema.Description, "SERVICE_GUIDANCE")
				}
				expected := 0
				if want != "" {
					expected = 1
				}
				if count != expected {
					t.Fatalf("direct schemas: guidance count %d, want %d", count, expected)
				}
				result, err := actool.NewSearchExtraTools(actool.NewRegistry(tools...), []string{tools[1].Name()}).Call(ctx, json.RawMessage(`{"query":"select:mcp__fixture__b"}`), nil)
				if err != nil || strings.Count(result.Flatten(), "SERVICE_GUIDANCE") != expected || !strings.Contains(result.Flatten(), "probe b") {
					t.Fatalf("deferred schema missing: %v %s", err, result.Flatten())
				}
			})
		}
	}
}
