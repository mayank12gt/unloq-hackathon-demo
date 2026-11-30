# Unloq: Personalised Deals for AI Agents (Hackathon Build Plan)

## Pitch in one line
When a buyer asks an AI agent to shop for them, the agent sends Unloq a **Buy Intent**. Unloq combines that live intent with its own data about the buyer and builds a **personalised deal at request time**, within guardrails the brand sets. Every deal gets an **Unloq Score** that both the agent and the buyer can see.

## What we demo (5 min)
1. **The problem (30s):** agents scrape coupons that are often expired, and everyone gets the same offer.
2. **Same prompt, different buyer (1.5m):** "best headphones under 5k for the gym" as Mayank, then as Ishita. Different deals, different brands. Hammer is surfaced for Mayank.
3. **Different intent (45s):** for Mayank, the same budget as "a gift for my brother, need it by Friday". The deal changes.
4. **Edit the buyer's data, then the merchant policy (1.25m):** switch Mayank's preference from vouchers to points and re-run. Then narrow Hammer's range or change a score weight and re-run. The deal and score update live.
5. **Close (1m):** guardrails (fishing for a bigger deal returns the same one). One MCP server works for every AI platform.

## Architecture
```
Claude Desktop
  └─ Unloq extension (.mcpb) ─stdio─► `unloq mcp`  (MCP adapter)
                                        tool: find_personalised_deals
                                        UI:   ui://unloq/deals.html (MCP App deal cards)
                                        │ HTTP (+ X-Unloq-User from install config)
                                        ▼
Browser ─► /console ──REST──►  `unloq serve` :8080
                                 engine · in-memory store (seed.json) · live feed
```
A single Go binary with two subcommands. All state lives in memory and can be reset.

**The backend doesn't depend on any one channel.** The engine sits behind a single service, `DealService.Generate(BuyIntent, User)`. REST, MCP and the optional custom chat are thin adapters that all call that service. The Buy Intent JSON schema is defined once (`internal/intent/schema.json`) and reused as both the MCP tool schema and the Claude API tool schema. Every Buy Intent carries `source` (`claude-desktop`, `unloq-chat`, `chatgpt`, …), which is shown in the live feed. That's visible proof of "one backend for every AI platform".

### Fallback / extension: Unloq's own chat interface
```
Browser /chat ──POST /api/v1/chat (SSE)──► chat orchestrator (Go, Anthropic Go SDK)
                                            ├─ system prompt (live categories, persona name)
                                            ├─ tool: find_personalised_deals (same schema)
                                            └─ calls DealService directly (in-process)
```
What gets added: the `/chat` page, the `/api/v1/chat` streaming endpoint, `ANTHROPIC_API_KEY`, and a server-side tool-use loop. The engine, data, console and card renderer don't change. The cards in `web/shared/deal-cards.js` are a single renderer used both by the MCP App iframe and by the chat page.

**How the buyer is identified:** if a demo persona override is set, it wins. Otherwise the `X-Unloq-User` header is used, which comes from the account ID entered when the extension was installed.

## Mock data (data-driven and extendable)
- **Categories are data, not code.** Each category in `seed.json` defines `id`, `name`, `aliases` (e.g. "earphones", "TWS") and its feature vocabulary. The engine doesn't contain any logic tied to a specific category.
- **Adding a category:** edit `seed.json`, or call `POST /api/v1/categories` and `POST /api/v1/products` at runtime. The MCP tool description and the chat system prompt are built from the live category list, so agents see new categories without code changes.
- **Initial categories:** headphones (main demo), smartwatches, bluetooth speakers, power banks, running shoes. The last one has different brands, to show the system isn't limited to electronics.
- **Brands, all taking part in Unloq:** boAt, Sony, JBL, Noise, Boult, Hammer, Fire-Boltt, Amazfit, Mi, Ambrane, Campus, ASICS. Each has its own incentive policy: `min_pct`, `max_pct`, `budget_total` / `budget_used`, `per_user_cap_inr`, `allowed_types`, `point_value_inr`, plus `popularity` and `rating`.
- **Products:** about 40, priced ₹800–₹15k, with features drawn from each category's vocabulary.
- **Personas:**

| Persona | History | Preference | Price sensitivity |
|---|---|---|---|
| Mayank | Hammer ×2 (40 days ago) | points | low |
| Ishita | none (new) | instant discount | high |
| Manideep | Sony ×1 (220 days ago, lapsed) | vouchers | medium |

## Engine
1. **Candidates:** products in the category with the must-have features, priced up to 110% of the budget, because a deal can bring a product back under budget.
2. **Facts from Unloq data, never from the agent:** new to brand, lapsed, loyal.
3. **Need:** `need = clamp(w_new·new + w_ps·price_sensitivity + w_bp·budget_pressure + w_lapsed·lapsed − w_loyal·loyalty, 0, 1)`
4. **Reward:** `reward = price × (min_pct + (max_pct − min_pct) × need)`. A gift intent or urgency nudges `need`.
5. **Guardrails:** cap the reward at the per-user cap and at the brand's remaining budget. Lock the deal per user and SKU for the session. Editing a persona clears that buyer's locks.
6. **Mix:** split the reward across the allowed types using preference weights. A preference stated in the Buy Intent overrides the persona's stored one.
7. **Unloq Score (0–100):** `wv·reward_value + wa·brand_affinity + wp·popularity + wm·preference_match + wf·intent_fit`. Comes with a breakdown and "why" reasons.
8. **Output:** rank by score and return the top 3. A deal gets `discovered: true` when its brand wasn't mentioned in the prompt.

All weights can be edited live in the console.

## Interfaces
**MCP tool `find_personalised_deals`:** input is the Buy Intent: `query, category, budget_max, purpose, must_have[], reward_preference, urgency, is_gift, agent_context`. It returns `summary` plus `deals[]`, where each deal has brand, product, reward components, final_price, unloq_score with breakdown, why[], discovered, valid_until and cta_url. It also returns `guardrails_applied[]`.

**REST:**
| Method | Path | Purpose |
|---|---|---|
| POST | /api/v1/buy-intents | run engine |
| POST | /api/v1/buy-intents/{id}/rerun | re-run with current settings, returns before/after |
| GET/PUT | /api/v1/brands, /api/v1/brands/{id}/policy | merchant policy |
| GET/PUT | /api/v1/config/weights | need + score weights |
| GET/PUT | /api/v1/personas, /api/v1/personas/{id} | view/edit personas |
| PUT/DELETE | /api/v1/demo/active-persona | demo override |
| GET | /api/v1/feed | live intents + deals |
| POST | /api/v1/demo/reset | restore seed |
| GET/POST | /api/v1/categories, /api/v1/products | catalogue (add categories/products at runtime) |
| POST | /api/v1/chat | (optional) custom chat, SSE stream of text + deals |

CORS is enabled so a separately hosted chat frontend could also call the API.

## UI
- **/console:** a "Demo controls" strip (switch persona, persona editor, use real identity, reset), followed by the merchant console (brand policy sliders, weight sliders, live Buy Intent feed with Re-run and a before/after diff). Plain HTML and JS embedded with `go:embed`, with a placeholder Unloq brand.
- **Deal cards (MCP App):** one card per deal, showing product, final price, the reward split, the Unloq Score as a ring with an expandable breakdown, the "why" reasons, a "Personalised for {name}" label, a "New find" badge when `discovered` is true, and a CTA.

## Repo layout
```
cmd/unloq/main.go            # serve | mcp
internal/model/              # types
internal/intent/             # Buy Intent schema (shared by MCP + chat), validation
internal/store/              # in-memory store, seed loader, reset
internal/engine/             # need, reward, mix, guardrails, score (+ tests)
internal/service/            # DealService: the single entry point for all channels
internal/api/                # REST handlers
internal/mcpserver/          # MCP tool + ui:// resource, HTTP client to serve
internal/chat/               # (optional) Claude API tool-use loop for /chat
web/shared/deal-cards.js     # one card renderer for the MCP App and the chat
web/console/index.html
web/cards/deals.html         # MCP App wrapper around deal-cards.js
web/chat/index.html          # (optional) Unloq chat UI
data/seed.json
extension/manifest.json, icon.png  → dist/unloq.mcpb
postman/                     # collection for testing and as a backup demo
DEMO.md                      # run steps + 5-min script
```

## Build order (each step ends in a working checkpoint)
| # | Step | Checkpoint | Est. |
|---|---|---|---|
| 1 | Model, seed data, engine, unit tests | `go test` shows Mayank ≠ Ishita ≠ Manideep for the same intent | 1h |
| 2 | REST API + `serve` | Postman collection passes | 30m |
| 3 | MCP adapter + `.mcpb` packaging, returning text only | Claude Desktop calls the tool and shows the deals **(core demo is safe)** | 45m |
| 4 | MCP App deal cards | Cards render in Claude Desktop (tested early because of a known rendering issue; fallback is the text output) | 1h |
| 5 | Console: demo controls, persona editor, policies, weights, feed, re-run | Every change visibly changes the deal | 1h15m |
| 6 | DEMO.md, reset, dry run | Full 5-minute run-through | 30m |
| 7 | *(Only if needed)* Custom chat: `/chat` + `/api/v1/chat` | Same prompt works in the Unloq chat with the same cards | 1.5h |

Step 7 becomes the main path if Claude Desktop is unreliable at step 3. It reuses everything from steps 1, 2, 4 and 5.

**If time runs short:** cut the cards (step 4) before cutting the console (step 5). The console proves the core story.
