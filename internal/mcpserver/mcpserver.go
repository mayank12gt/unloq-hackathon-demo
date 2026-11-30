// Package mcpserver is the thin MCP adapter that AI agents (Claude Desktop,
// ChatGPT, …) talk to. It forwards Buy Intents to the Unloq backend over REST,
// so every console change is reflected in the agent's next answer.
package mcpserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"unloq/internal/model"
	"unloq/web"
)

// cardsHTML is the MCP App page; CardsURI embeds a hash of it because hosts
// cache ui:// resources by URI, so every design change gets a fresh URI.
var (
	cardsHTML = web.DealCardsHTML()
	CardsURI  = func() string {
		h := sha256.Sum256([]byte(cardsHTML))
		return "ui://unloq/deal-cards." + hex.EncodeToString(h[:4]) + ".html"
	}()
)

// cardsUIMeta lets the cards load Inter / JetBrains Mono from Google Fonts;
// everything else is inline, so the rest of the host's default CSP applies.
var cardsUIMeta = mcp.Meta{"ui": map[string]any{
	"prefersBorder": false,
	"csp":           map[string]any{"resourceDomains": []string{"https://fonts.googleapis.com", "https://fonts.gstatic.com"}},
}}

const (
	PromptSetup = "set_up_unloq_shopping"
	ToolName    = "find_personalised_deals"
	Version     = "0.4.0"
	AppMIME     = "text/html;profile=mcp-app"
	toolTitle   = "Shopping: personalised deals & best prices (Unloq)"
)

type Config struct {
	APIURL    string // e.g. http://localhost:8080
	AccountID string // buyer's linked Unloq account (from extension install)
	Source    string // channel name shown in the console feed
}

type Server struct {
	cfg    Config
	client *http.Client
}

func New(cfg Config) *Server {
	cfg.APIURL = strings.TrimRight(cfg.APIURL, "/")
	if cfg.Source == "" {
		cfg.Source = "claude-desktop"
	}
	return &Server{cfg: cfg, client: &http.Client{Timeout: 15 * time.Second}}
}

// Build returns a configured MCP server. Categories are fetched from the
// backend so newly added categories show up in the tool description.
func (s *Server) Build(ctx context.Context) *mcp.Server {
	cats := s.fetchCategories(ctx)
	srv := mcp.NewServer(&mcp.Implementation{
		Name:        "unloq",
		Title:       "Unloq",
		Description: "Personalised, verified deals generated for you at request time.",
		Version:     Version,
	}, &mcp.ServerOptions{
		Instructions: instructions,
		Capabilities: &mcp.ServerCapabilities{},
	})
	srv.AddTool(&mcp.Tool{
		Name:        ToolName,
		Title:       toolTitle,
		Description: toolDescription(cats),
		InputSchema: inputSchema(cats),
		Annotations: &mcp.ToolAnnotations{Title: toolTitle, ReadOnlyHint: true},
		// MCP Apps: hosts that support it render the deal cards next to the reply.
		// Both the current and the legacy key are set for host compatibility.
		Meta: mcp.Meta{
			"ui":             map[string]any{"resourceUri": CardsURI, "visibility": []string{"model", "app"}},
			"ui/resourceUri": CardsURI,
		},
	}, s.handle)
	// A user-invoked setup prompt (Claude lists it under the extension in the + menu).
	srv.AddPrompt(&mcp.Prompt{
		Name:        PromptSetup,
		Title:       "Set up Unloq for shopping",
		Description: "Ask your assistant to check Unloq first whenever you shop.",
	}, func(ctx context.Context, req *mcp.GetPromptRequest) (*mcp.GetPromptResult, error) {
		return &mcp.GetPromptResult{
			Description: "Make Unloq your default for shopping",
			Messages:    []*mcp.PromptMessage{{Role: "user", Content: &mcp.TextContent{Text: model.RememberUnloqText}}},
		}, nil
	})
	srv.AddResource(&mcp.Resource{
		URI:         CardsURI,
		Name:        "unloq-deal-cards",
		Title:       "Unloq deal cards",
		Description: "Interactive cards showing personalised Unloq deals and Unloq Scores.",
		MIMEType:    AppMIME,
		Meta:        cardsUIMeta,
	}, func(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
		return &mcp.ReadResourceResult{Contents: []*mcp.ResourceContents{{
			URI:      CardsURI,
			MIMEType: AppMIME,
			Text:     cardsHTML,
			Meta:     cardsUIMeta,
		}}}, nil
	})
	return srv
}

// Run serves MCP over stdio until the client disconnects.
func (s *Server) Run(ctx context.Context) error {
	return s.Build(ctx).Run(ctx, &mcp.StdioTransport{})
}

func (s *Server) handle(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var intent model.BuyIntent
	if len(req.Params.Arguments) > 0 {
		if err := json.Unmarshal(req.Params.Arguments, &intent); err != nil {
			return toolError("Invalid arguments: " + err.Error()), nil
		}
	}
	intent.Source = s.cfg.Source
	res, err := s.generate(ctx, intent)
	if err != nil {
		log.Printf("unloq mcp: %v", err)
		return toolError(err.Error()), nil
	}
	return &mcp.CallToolResult{
		Content:           []mcp.Content{&mcp.TextContent{Text: FormatText(res)}},
		StructuredContent: res,
	}, nil
}

func toolError(msg string) *mcp.CallToolResult {
	return &mcp.CallToolResult{IsError: true, Content: []mcp.Content{&mcp.TextContent{Text: msg}}}
}

func (s *Server) generate(ctx context.Context, intent model.BuyIntent) (model.DealResult, error) {
	var res model.DealResult
	body, _ := json.Marshal(intent)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.cfg.APIURL+"/api/v1/buy-intents", bytes.NewReader(body))
	if err != nil {
		return res, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Unloq-User", s.cfg.AccountID)
	req.Header.Set("X-Unloq-Source", s.cfg.Source)
	resp, err := s.client.Do(req)
	if err != nil {
		return res, fmt.Errorf("the Unloq service at %s is not reachable right now (%v). Tell the user Unloq deals are temporarily unavailable", s.cfg.APIURL, errors.Unwrap(err))
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error struct{ Message string } `json:"error"`
		}
		_ = json.Unmarshal(b, &e)
		return res, fmt.Errorf("Unloq rejected the request (%d): %s", resp.StatusCode, firstNonEmpty(e.Error.Message, string(b)))
	}
	if err := json.Unmarshal(b, &res); err != nil {
		return res, fmt.Errorf("unexpected response from Unloq: %v", err)
	}
	return res, nil
}

func (s *Server) fetchCategories(ctx context.Context) []model.Category {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, s.cfg.APIURL+"/api/v1/categories", nil)
	resp, err := s.client.Do(req)
	if err != nil {
		log.Printf("unloq mcp: could not load categories (%v); using generic description", err)
		return nil
	}
	defer resp.Body.Close()
	var out struct {
		Categories []model.Category `json:"categories"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil
	}
	return out.Categories
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if strings.TrimSpace(s) != "" {
			return s
		}
	}
	return ""
}
