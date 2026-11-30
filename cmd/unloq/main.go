// Command unloq runs the Unloq agentic-deals demo.
//
//	unloq serve  run the backend: REST API + merchant console (/console)
//	unloq mcp    MCP server over stdio (what the Claude Desktop extension runs)
//	unloq demo   print deals for every persona for a sample Buy Intent
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"unloq/data"
	"unloq/internal/api"
	"unloq/internal/mcpserver"
	"unloq/internal/model"
	"unloq/internal/service"
	"unloq/internal/store"
	"unloq/web"
)

func main() {
	cmd := "demo"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	switch cmd {
	case "serve":
		runServe(os.Args[2:])
	case "mcp":
		runMCP(os.Args[2:])
	case "demo":
		runDemo(os.Args[2:])
	default:
		fmt.Fprintf(os.Stderr, "unknown command %q (available: serve, mcp, demo)\n", cmd)
		os.Exit(2)
	}
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func loadStore(seedPath string) *store.Store {
	seed := data.SeedJSON
	if seedPath != "" {
		b, err := os.ReadFile(seedPath)
		if err != nil {
			log.Fatalf("read seed: %v", err)
		}
		seed = b
	}
	st, err := store.New(seed)
	if err != nil {
		log.Fatalf("load seed: %v", err)
	}
	return st
}

func runServe(args []string) {
	fs := flag.NewFlagSet("serve", flag.ExitOnError)
	addr := fs.String("addr", envOr("UNLOQ_ADDR", ":8080"), "listen address")
	seedPath := fs.String("seed", os.Getenv("UNLOQ_SEED"), "path to a seed JSON (default: embedded data/seed.json)")
	_ = fs.Parse(args)

	svc := service.New(loadStore(*seedPath))
	mux := http.NewServeMux()
	api.New(svc).Routes(mux)
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/console", http.StatusFound)
	})
	ui := web.Handler()
	mux.Handle("GET /console", ui)
	mux.Handle("GET /shared/", ui)
	mux.Handle("GET /cards/", ui)

	srv := &http.Server{Addr: *addr, Handler: api.WithCORS(api.WithLogging(mux)), ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Unloq backend listening on %s  (console: http://localhost%s/console)", *addr, *addr)
	log.Fatal(srv.ListenAndServe())
}

// runMCP speaks MCP on stdin/stdout. Logs go to stderr (stdout is the protocol).
func runMCP(args []string) {
	fs := flag.NewFlagSet("mcp", flag.ExitOnError)
	apiURL := fs.String("api", envOr("UNLOQ_API_URL", "http://localhost:8080"), "Unloq backend URL")
	account := fs.String("account", os.Getenv("UNLOQ_ACCOUNT_ID"), "buyer's linked Unloq account id")
	source := fs.String("source", envOr("UNLOQ_SOURCE", "claude-desktop"), "channel name shown in the console feed")
	_ = fs.Parse(args)
	if strings.HasPrefix(*account, "${") { // unset extension setting arrives as a literal placeholder
		*account = ""
	}
	log.SetOutput(os.Stderr)
	log.Printf("unloq mcp: backend=%s account=%s source=%s", *apiURL, *account, *source)
	srv := mcpserver.New(mcpserver.Config{APIURL: *apiURL, AccountID: *account, Source: *source})
	if err := srv.Run(context.Background()); err != nil {
		log.Fatalf("unloq mcp: %v", err)
	}
}

// runDemo prints deals for each persona. Optional arg: a Buy Intent as JSON.
func runDemo(args []string) {
	intent := model.BuyIntent{Query: "best headphones under 5k for the gym", Category: "headphones", BudgetMaxINR: 5000, MustHave: []string{"sweatproof", "mic"}, Source: "cli"}
	if len(args) > 0 {
		if err := json.Unmarshal([]byte(args[0]), &intent); err != nil {
			fmt.Fprintln(os.Stderr, "bad intent JSON:", err)
			os.Exit(2)
		}
	}
	st, err := store.New(data.SeedJSON)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	svc := service.New(st)
	fmt.Printf("Buy Intent: %q\n", intent.Query)
	for _, p := range st.Personas() {
		res, err := svc.Generate(intent, p.ID)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("\n── %s (%s) ──\n", p.Name, p.AccountID)
		for _, d := range res.Deals {
			var parts []string
			for _, c := range d.Reward.Components {
				parts = append(parts, c.Label)
			}
			fmt.Printf("  #%d  %-24s  ₹%-6.0f → ₹%-6.0f  %-5s  Unloq Score %d\n      %s\n", d.Rank, d.Product.Name, d.Product.PriceINR, d.FinalPriceINR, fmt.Sprintf("%.1f%%", d.Reward.Percent), d.UnloqScore.Total, strings.Join(parts, " + "))
			for _, w := range d.Why {
				fmt.Printf("      · %s\n", w)
			}
		}
	}
}
