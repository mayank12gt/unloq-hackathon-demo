# Unloq: personalised deals for AI agents

An AI shopping agent such as Claude sends Unloq a **Buy Intent**. Unloq combines that live intent with the buyer's Unloq data to build a **personalised reward at request time**: an instant discount, points or a voucher, always inside the brand's guardrails. Each deal is ranked by an **Unloq Score**, which rates deal quality for that buyer.

```
Claude Desktop ─(Unloq extension .mcpb, stdio MCP)─► unloq mcp ─HTTP─► unloq serve :8080
                 deal cards rendered via MCP Apps                        engine · REST API · /console
```

## Quick start
```bash
go build -o bin/unloq ./cmd/unloq
./bin/unloq serve                         # http://localhost:8080/console
./scripts/build-extension.sh && open dist/unloq.mcpb   # install in Claude Desktop
go run ./cmd/unloq demo                   # print deals for each persona in the terminal
```

- **Team guide (architecture, demo prompts, Q&A, GEO pitch):** [GUIDE.md](GUIDE.md)
- **Demo script and setup:** [DEMO.md](DEMO.md)
- **Design:** [PLAN.md](PLAN.md)
- **API tests:** `postman collection run "postman/collections/Unloq Deals API"` (with `serve` running)
- **Unit tests:** `go test ./...`

## Layout
| Path | What |
|---|---|
| `internal/engine` | Need → reward → guardrails → reward mix → Unloq Score (pure, tested) |
| `internal/service` | Single entry point for every channel: buyer resolution, session locks, feed, re-run |
| `internal/api` | REST API used by the console, the MCP adapter, and any custom chat |
| `internal/mcpserver` | MCP tool `find_personalised_deals` plus the `ui://` deal-cards resource |
| `web/` | Shared deal-card renderer, MCP App page, merchant console |
| `web/img/products/` | Product photos from Wikimedia Commons (credits and licences in `CREDITS.md`) |
| `data/seed.json` | Categories, brands and policies, products, personas, weights (data only, so it's extendable) |
| `extension/` | Claude Desktop extension manifest and icon |
| `skill/unloq-shopping/` | Claude skill that tells Claude when and how to use Unloq for shopping (packaged as `dist/unloq-shopping.zip`) |
