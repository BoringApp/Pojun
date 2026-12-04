package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	actool "github.com/Autumn-27/norma/tool"
)

func TestBM25MCPInstructions(t *testing.T) {
	a := actool.Build(actool.Spec{Name: "mcp__fixture__a", Description: "service probe", Prompt: actool.MCPServerPrompt("fixture", "SERVICE_GUIDANCE"), Schema: obj(nil)})
	b := actool.Build(actool.Spec{Name: "mcp__fixture__b", Description: "service probe", Prompt: actool.MCPServerPrompt("fixture", "SERVICE_GUIDANCE"), Schema: obj(nil)})
	search := buildToolSearchTool([]actool.CoreTool{a, b}, map[string]bool{a.Name(): true, b.Name(): true})
	for _, limit := range []int{1, 2} {
		query, _ := json.Marshal(map[string]any{"query": "service probe", "limit": limit})
		result, err := search.Call(context.Background(), query, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(result.Flatten(), "SERVICE_GUIDANCE") != 1 {
			t.Fatalf("limit %d lost or duplicated guidance: %s", limit, result.Flatten())
		}
		var decoded struct {
			Matches []struct {
				Name        string `json:"name"`
				Deferred    bool   `json:"deferred"`
				InvokeWith  string `json:"invoke_with"`
				InputSchema any    `json:"input_schema"`
			} `json:"matches"`
		}
		if err := json.Unmarshal([]byte(result.Flatten()), &decoded); err != nil {
			t.Fatal(err)
		}
		if len(decoded.Matches) != limit {
			t.Fatalf("limit %d returned %d matches", limit, len(decoded.Matches))
		}
		for _, match := range decoded.Matches {
			if !match.Deferred || match.InvokeWith != "ExecuteExtraTool" || match.InputSchema == nil {
				t.Fatalf("discovery metadata changed: %+v", match)
			}
		}
	}
}

func TestBM25OrdinaryPrompt(t *testing.T) {
	tool := actool.Build(actool.Spec{Name: "ordinary_tool", Description: "ordinary probe", Prompt: "EXTENDED_GUIDANCE", Schema: obj(nil)})
	search := buildToolSearchTool([]actool.CoreTool{tool}, nil)
	result, err := search.Call(context.Background(), json.RawMessage(`{"query":"ordinary probe"}`), nil)
	if err != nil || !strings.Contains(result.Flatten(), "ordinary probe\\n\\nEXTENDED_GUIDANCE") {
		t.Fatalf("ordinary Prompt missing from search: %v %s", err, result.Flatten())
	}
}
