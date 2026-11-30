package mcpserver

import (
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"unloq/data"
	"unloq/internal/api"
	"unloq/internal/model"
	"unloq/internal/service"
	"unloq/internal/store"
)

func connect(t *testing.T, apiURL, account string) (*mcp.ClientSession, *store.Store) {
	t.Helper()
	ctx := context.Background()
	st, _ := store.New(data.SeedJSON)
	if apiURL == "" {
		backend := httptest.NewServer(api.New(service.New(st)).Handler())
		t.Cleanup(backend.Close)
		apiURL = backend.URL
	}
	srv := New(Config{APIURL: apiURL, AccountID: account}).Build(ctx)
	ct, stt := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, stt, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cs.Close() })
	return cs, st
}

func TestToolListedWithLiveCategories(t *testing.T) {
	cs, _ := connect(t, "", "UNQ-1001")
	tools, err := cs.ListTools(context.Background(), nil)
	if err != nil || len(tools.Tools) != 1 {
		t.Fatalf("tools: %v %v", tools, err)
	}
	tool := tools.Tools[0]
	if tool.Name != ToolName || !strings.Contains(tool.Description, "Running Shoes") {
		t.Errorf("description should list live categories: %s", tool.Description)
	}
}

func TestCallToolReturnsPersonalisedDeals(t *testing.T) {
	cs, st := connect(t, "", "UNQ-1001")
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolName, Arguments: map[string]any{
		"query": "best headphones under 5k for the gym", "category": "headphones", "budget_max": 5000, "must_have": []string{"sweatproof", "mic"},
	}})
	if err != nil || res.IsError {
		t.Fatalf("call failed: %v %+v", err, res)
	}
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "for Priya") || !strings.Contains(text, "1. Hammer Bash Sport") || !strings.Contains(text, "Unloq Score") {
		t.Errorf("unexpected text:\n%s", text)
	}
	var dr model.DealResult
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &dr); err != nil || len(dr.Deals) != 5 {
		t.Fatalf("structured content: %v %d", err, len(dr.Deals))
	}
	if feed := st.Feed(1); len(feed) != 1 || feed[0].Source != "claude-desktop" {
		t.Errorf("feed should show claude-desktop source: %+v", feed)
	}
}

func TestBackendDownIsToolError(t *testing.T) {
	cs, _ := connect(t, "http://127.0.0.1:1", "UNQ-1001")
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolName, Arguments: map[string]any{"query": "headphones"}})
	if err != nil || !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "not reachable") {
		t.Fatalf("want tool error, got %v %+v", err, res)
	}
}

func TestToolDeclaresDealCardsUI(t *testing.T) {
	cs, _ := connect(t, "", "UNQ-1001")
	tools, _ := cs.ListTools(context.Background(), nil)
	meta := tools.Tools[0].Meta
	ui, _ := meta["ui"].(map[string]any)
	if ui["resourceUri"] != CardsURI || meta["ui/resourceUri"] != CardsURI {
		t.Fatalf("tool _meta missing ui resource: %v", meta)
	}
	res, err := cs.ReadResource(context.Background(), &mcp.ReadResourceParams{URI: CardsURI})
	if err != nil || len(res.Contents) != 1 {
		t.Fatalf("read resource: %v", err)
	}
	c := res.Contents[0]
	if c.MIMEType != AppMIME {
		t.Errorf("mime = %q", c.MIMEType)
	}
	for _, want := range []string{"UnloqDealCards", "ui/initialize", "ui/notifications/tool-result", ".u-deal", "window.UNLOQ_IMAGES", "data:image/jpeg;base64,"} {
		if !strings.Contains(c.Text, want) {
			t.Errorf("cards HTML missing %q", want)
		}
	}
	if strings.Contains(c.Text, "__DEAL_CARDS_") || strings.Contains(c.Text, "__PRODUCT_IMAGES__") || strings.Contains(c.Text, "<script src=") {
		t.Error("cards HTML must be self-contained with placeholders filled")
	}
}
