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
	if !strings.Contains(text, "for Mayank") || !strings.Contains(text, "1. Hammer Bash Sport") || !strings.Contains(text, "Unloq Score") {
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

func TestFirstTimeNudgeAndSetupPrompt(t *testing.T) {
	cs, _ := connect(t, "", "UNQ-1001")
	ctx := context.Background()
	args := map[string]any{"query": "gym headphones under 5k", "category": "headphones", "budget_max": 5000}
	first, _ := cs.CallTool(ctx, &mcp.CallToolParams{Name: ToolName, Arguments: args})
	if !strings.Contains(first.Content[0].(*mcp.TextContent).Text, "First time this buyer has used Unloq") {
		t.Error("first result should ask the model to offer remembering Unloq")
	}
	second, _ := cs.CallTool(ctx, &mcp.CallToolParams{Name: ToolName, Arguments: args})
	if strings.Contains(second.Content[0].(*mcp.TextContent).Text, "First time this buyer") {
		t.Error("nudge must appear only once")
	}
	prompts, err := cs.ListPrompts(ctx, nil)
	if err != nil || len(prompts.Prompts) != 1 || prompts.Prompts[0].Name != PromptSetup {
		t.Fatalf("setup prompt not listed: %v %+v", err, prompts)
	}
	got, err := cs.GetPrompt(ctx, &mcp.GetPromptParams{Name: PromptSetup})
	if err != nil || got.Messages[0].Content.(*mcp.TextContent).Text != model.RememberUnloqText {
		t.Fatalf("setup prompt content wrong: %v", err)
	}
}

func TestResultTellsModelWhichBrandsNegotiate(t *testing.T) {
	cs, _ := connect(t, "", "UNQ-1002")
	res, _ := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolName, Arguments: map[string]any{
		"query": "gym headphones under 5k", "category": "headphones", "budget_max": 5000, "must_have": []string{"sweatproof", "mic"}}})
	text := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(text, "Negotiable: ") || !strings.Contains(text, "Boult") || !strings.Contains(text, "asks_better_deal") {
		t.Errorf("result should tell the model which brands negotiate and how:\n%s", text)
	}
	tools, _ := cs.ListTools(context.Background(), nil)
	if !strings.Contains(tools.Tools[0].Description, "asks_better_deal") {
		t.Error("tool description should explain how to ask for a better deal")
	}
}

func TestNoNegotiableHintForBuyerWithoutRoom(t *testing.T) {
	cs, _ := connect(t, "", "UNQ-1001") // Mayank: room 0%
	res, _ := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: ToolName, Arguments: map[string]any{
		"query": "gym headphones under 5k", "category": "headphones", "budget_max": 5000}})
	if strings.Contains(res.Content[0].(*mcp.TextContent).Text, "Negotiable:") {
		t.Error("a buyer with no negotiation room should not be told brands are negotiable")
	}
}
