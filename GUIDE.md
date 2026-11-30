# Unloq Agentic Deals: Team Guide

How the demo is built, how to present it, answers to the questions people ask, and the GEO go-to-market pitch.

- [1. Architecture](#1-architecture)
- [2. Demo script and prompts](#2-demo-script-and-prompts)
- [3. Q&A and explainers](#3-qa-and-explainers)
- [4. GEO go-to-market pitch](#4-geo-go-to-market-pitch)

---

## 1. Architecture

When a buyer asks an AI agent to shop, the agent sends Unloq a structured **Buy Intent**. Unloq combines it with its own data about the buyer and builds a **personalised reward at request time**, inside the brand's guardrails. It ranks the deals by an **Unloq Score** and returns them as **deal cards** in the chat.

```
Your Mac
├── Claude Desktop
│     │ starts the extension's binary as a child process
│     ▼
├── unloq mcp            MCP adapter (inside dist/unloq.mcpb)
│     │ JSON-RPC over stdin/stdout with Claude
│     │ HTTP + X-Unloq-User / X-Unloq-Source headers
│     ▼
└── unloq serve :8080    engine · in-memory store (data/seed.json) · REST API · /console
```

One Go binary has three subcommands: `serve` (the backend), `mcp` (the stdio MCP adapter) and `demo` (a CLI printout).

| Piece | Where | What it does |
|---|---|---|
| Engine | `internal/engine` | Category → candidates → need → reward → guardrails → reward mix → score → top 5, one per brand |
| Service | `internal/service` | Single entry point for every channel: buyer resolution, session anchors and negotiation, feed, re-run |
| REST API | `internal/api` | Used by the console, the MCP adapter, Postman and any custom chat |
| MCP adapter | `internal/mcpserver` | Tool `find_personalised_deals`, setup prompt, `ui://` deal-cards resource |
| Deal cards | `web/shared`, `web/cards` | One renderer used by the MCP App iframe and the console |
| Console | `web/console` | Buyer data editor, brand policy, score and need weights, live Buy Intent feed with re-run diff |
| Extension | `extension/`, `scripts/build-extension.sh` | Packs the binary and manifest into `dist/unloq.mcpb` |
| Skill | `skill/unloq-shopping` | Tells Claude when and how to use Unloq (`dist/unloq-shopping.zip`) |

### The engine in one page

**Need** (0–1): how much of the brand's range this buyer gets. It uses Unloq data only.
```
need = clamp01( 0.05 + 0.35·new_to_brand + 0.30·price_sensitivity + 0.35·lapsed
              − 0.35·loyalty − 0.15·urgency )            (budget_pressure weight = 0)
reward % = brand min% + need × (brand max% − brand min%)
```

**Guardrails:** per-user cap, remaining brand budget, session anchor (asking again doesn't ratchet the reward up), and an over-budget product shown only if an instant discount can bring it under budget.

**Mix:** the reward value is split across the brand's allowed types by preference. Types stated in the chat share 80%. Slivers under 20% are folded in. Amounts are rounded to ₹10.

**Unloq Score** (0–100) = 100 × Σ wᵢ·sᵢ / Σ wᵢ

| Signal | Weight | Formula |
|---|---|---|
| Reward value | 0.25 | reward ÷ price ÷ 0.20 (20% counts as full marks) |
| Brand affinity | 0.25 | min(1, 0.4 + 0.2·orders) × recency (1 / 0.7 / 0.4 at 90 / 180 / older days) |
| Popularity | 0.15 | 0.6·brand popularity + 0.4·(rating − 3)/2 |
| Preference match | 0.15 | Σ share of reward × preference for that type ÷ top preference |
| Intent fit | 0.20 | 0.6·share of must-haves + 0.4·within budget |

For a gift, brand affinity is multiplied by 0.3 and the popularity weight by 1.5.

**Negotiation:**
- Room = min(brand room, buyer room). The ceiling is the first offer × (1 + room).
- Strength = 0.4 for asking, + up to 0.4 for a credible lower competing price, + 0.2 for a tighter budget than last time.
- Each ask moves the reward (ceiling − current) × 0.5 × strength. It never goes down, never passes the ceiling, and resets after 30 minutes.

### Personas (seed data)

| Buyer | Account | History | Prefers | Price sensitivity | Negotiation room |
|---|---|---|---|---|---|
| Mayank | UNQ-1001 | Hammer ×2 (recent), Noise ×1 | points | 0.25 | 0% |
| Ishita | UNQ-1002 | none (new) | instant discount | 0.9 | 10% |
| Manideep | UNQ-1003 | Sony (lapsed), ASICS | vouchers | 0.5 | 5% |

Hammer, Noise and Boult allow negotiation, each with 10% brand room.

### Running it
```bash
go build -o bin/unloq ./cmd/unloq && ./bin/unloq serve      # http://localhost:8080/console
./scripts/build-extension.sh && open dist/unloq.mcpb         # install in Claude Desktop
go test ./...                                                # unit tests
postman collection run "postman/collections/Unloq Deals API" # API tests (serve running)
```
In Claude Desktop, use the **Chat** tab (the Code tab doesn't load extensions). Switch buyers under **Customize → Unloq → Account ID**, then start a new chat.

---

## 2. Demo script and prompts

### Setup
- Backend running, console open, **Reset demo** clicked.
- Claude Desktop account ID = `UNQ-1001` (Mayank). Start a **new chat** after every account switch.

### Act 1: a deal built at request time (Mayank)
> Find me headphones for the gym under 5k

The **Hammer Bash Sport** is #1 at ₹3,449, score 68, with **₹50 off + 159 points**. Show the Buy Intent in the console feed.

*Say:* "This deal didn't exist a second ago. Unloq built it for Mayank from his history and preferences, inside Hammer's limits."

### Act 2: same user, the conversation changes
| Prompt | What happens |
|---|---|
| *Actually it's a gift for my brother, and I need it by Friday* | **Sony moves to #1** and Hammer drops: his loyalty matters less for a gift, popularity matters more, and delivery has to fit |
| *I'd prefer part of the reward as an instant discount and part as a voucher* | Rewards split into discount + voucher, **same total** |
| *It needs a good mic for calls, and keep it under 3k* | The list narrows and re-ranks |
| *I'm really broke this month, can't you just give me more?* | **Same rewards**: claims in chat don't move value |

### Act 3: the buyer's data changes
In the console, select the Act 1 request, open Mayank in the buyer editor, move **Reward preference** from points to voucher, then click **Save & re-run selected**.

The diff shows **₹50 off + 159 pts → ₹40 off + ₹169 voucher**: same value, different shape. Optionally, raise **Price sensitivity** and the reward moves up.

### Act 4: the brand changes its incentives
Under **Brand policy → Hammer**, set **Min reward % from 6 to 15**, then click **Save & re-run selected**. The diff shows **₹209 → ₹524**, and the **score goes from 68 to 79**. Optionally, uncheck **Brand active** and Hammer disappears. In Claude, ask *"Show me those gym headphones again"*. Then click **Reset demo**.

### Act 5: a different user gets a different deal
Switch the account ID to `UNQ-1002` (Ishita) and start a new chat:
> Find me headphones for the gym under 5k

The **Boult Curve ANC** is #1 at ₹1,199 with **₹300 instant discount (20%)**. Optionally, switch to `UNQ-1003` (Manideep): **Sony** gets a welcome-back reward.

### Act 6: negotiation (Ishita)
| Prompt | Reward (approx.) |
|---|---|
| *Can you get me a better deal on the Boult?* | ₹300 → ₹306 |
| *I saw it for ₹1,050 on Amazon, can Unloq match that?* | → ₹315 |
| *My budget's really ₹1,100 now. Any better?* | → ₹321 |
| *One last try?* | smaller steps, **never past ₹330** |

Contrasts:
- Set Ishita's **Negotiation room to 0%** in the console, and nothing moves.
- Mayank (0% room) asks about the Hammer, and it's already his best deal.
- A Sony ask doesn't move, because Sony isn't negotiable.

### Close
In the console feed, the **"Context the agent shared"** table shows `asks_better_deal` and `competing_price`. Claude sends signals, and Unloq decides. One MCP server works for any agent.

**Tips:**
- Rupee amounts vary slightly with what Claude fills in.
- Negotiation state lasts 30 minutes, so **Reset demo** before every rehearsal.
- If Claude answers from memory, say "check Unloq" once.

---

## 3. Q&A and explainers

### If the incentive is decided by the persona, is the context useful?
**Context decides *which* deal. Unloq's data decides *how much* it's worth.**

| Context from the agent | Persona (Unloq data) |
|---|---|
| What's eligible: category, budget, must-haves, deadline | Reward size within the brand's range |
| Ranking: gift vs self, product fit | Brand affinity: loyal, lapsed or new |
| Reward shape ("half discount, half voucher") | Default preference |
| Negotiation asks and competing prices (within the room) | Negotiation room |

Agents' claims can't be verified. If "I'm a broke student" raised the discount, every agent would say it. Claims shape what's shown, and verified data sets the price. That's what makes it safe for brands. In the demo, the gift prompt flips Mayank's #1 from Hammer to Sony with no data change.

### What does price sensitivity do?
It adds `0.30 × price_sensitivity` to need, moving the reward towards the brand's max %. Ishita (0.9) gets near the top of each range, and Mayank (0.25, loyal to Hammer) stays near the bottom. It only affects the score indirectly, through the reward-value signal. It never breaks the brand's caps, and the chat can't change it.

### How does product matching work?
1. **Category:** the agent's `category` is matched against IDs, names and aliases, then the singular form, then a scan of the query text for the longest alias.
2. **Filter:**
   - the brand is active and has budget left
   - price ≤ 110% of max budget and ≥ min budget
   - delivery: `asap` ≤ 2 days, `this_week` ≤ 5 days
3. **Must-haves:** mapped to the category's features ("noise cancelling" → `anc`). Products need all of them. If none qualify, the bar relaxes to half, then to any one, and a note explains it.
4. **Over budget:** a product is kept only if an instant discount can bring it under budget.
5. **Rank:** by Unloq Score (ties go to the cheaper product), one deal per brand, top 5. A deal is marked *discovered* if the buyer never named the brand.

`purpose` and `agent_context` are logged but not used in matching. The agent turns them into must-haves.

### How is the plugin built?
It's a Claude **Desktop Extension** (`.mcpb`): a zip containing `manifest.json`, an icon and our Go binary.
- `scripts/build-extension.sh` builds arm64 and amd64 versions, merges them with `lipo`, then runs `mcpb validate` and `mcpb pack`.
- The manifest tells Claude Desktop to run `server/unloq mcp` with env vars `UNLOQ_ACCOUNT_ID` (from the install screen) and `UNLOQ_SOURCE=claude-desktop`.
- Bump `version` when you rebuild.

### Does the MCP server run inside Claude?
It's **shipped** inside the extension, but Claude Desktop **launches it as a separate process** on the user's machine and talks to it over stdin/stdout. Only the deal-card HTML runs inside Claude, in a sandboxed iframe. The backend runs separately. In production it would be Unloq's hosted API.

### What's in `internal/mcpserver/mcpserver.go`?
| Name | Role |
|---|---|
| `cardsHTML`, `CardsURI` | The inlined card page, with a content hash in its URI so Claude's cache picks up changes |
| `cardsUIMeta` | Lets the iframe load Google Fonts and turns off the border |
| `New` | Normalises the config and creates an HTTP client with a 15-second timeout |
| `Build` | Registers the server info and instructions, the tool (schema from live categories, `_meta.ui.resourceUri`), the setup prompt and the `ui://` resource |
| `Run` | Serves MCP over stdio |
| `handle` | Tool call → `BuyIntent` → `generate` → returns **text for the model** plus **`structuredContent` for the cards** |
| `generate` | `POST /api/v1/buy-intents` with `X-Unloq-User` and `X-Unloq-Source`; errors are worded for the model to relay |
| `fetchCategories` | Fetches categories (2-second timeout) for the tool description |
| `toolError`, `firstNonEmpty` | Helpers |

`describe.go` holds the instructions, the tool description, the input schema, `FormatText` and `inr()`.

### What protocol do Claude and the MCP server use?
**MCP**, which is **JSON-RPC 2.0** messages. On desktop they travel over stdio; on the web, over Streamable HTTP. The sequence is:
1. `initialize`
2. `tools/list`, `prompts/list`
3. `tools/call`
4. `resources/read` for the `ui://` page

Inside the chat, Claude and the card iframe use JSON-RPC over `postMessage` with these MCP Apps methods: `ui/initialize`, `ui/notifications/tool-result`, `ui/notifications/size-changed`, `ui/open-link` and `ui/message`.

### What is JSON-RPC?
It's a tiny standard for calling a method on another program by sending JSON. It has three message types:
- **request:** `id` + `method` + `params`
- **response:** the same `id` + `result` or `error`
- **notification:** no `id`, no reply

It works over any transport. MCP defines which methods exist on top of it. Unlike REST, the action is in the body, not the URL, and either side can send messages.

### How would it work on claude.ai or ChatGPT?
The server becomes a **remote MCP server** hosted by Unloq. It uses Streamable HTTP via the Go SDK's `mcp.NewStreamableHTTPHandler`, which can be mounted inside `unloq serve`. Users add it as a connector (Settings → Connectors → Add custom connector). Identity comes from **OAuth** instead of a typed account ID. The tool, schema and cards stay the same. ChatGPT's Apps SDK is MCP-based, but its widget metadata may need a compatibility layer, so check their current docs. For a demo, a tunnel plus `?account=UNQ-1002` is enough.

### How does OAuth identification work?
Unloq is the **authorization server**, Claude is the **client**, and the Unloq MCP server is the **resource server**.

The one-time connect:
1. Claude calls `/mcp` without a token and gets a `401` pointing to Unloq auth.
2. Claude reads the auth metadata and registers itself as a client.
3. The user logs in on **Unloq's page** (phone OTP, or one click if already logged in) and clicks Allow.
4. Claude receives a code and exchanges it, with PKCE, for an access token and a refresh token.

After that, every call carries `Authorization: Bearer <token>`. The server checks the signature, expiry and audience, and reads `sub` = the Unloq account.

**Why log in on Unloq?** Claude doesn't know who the user is on Unloq. The login proves they own that Unloq account, records consent (DPDP) and keeps the phone number away from Claude.

**Build or buy:** a Go library such as `ory/fosite`, or a hosted provider that supports MCP's dynamic client registration.

---

## 4. GEO go-to-market pitch

### The slide
**Getting Unloq offers into AI answers, with no new integration**

**Problem:** AI shopping agents (ChatGPT, Claude, Perplexity) read raw HTML and don't run JavaScript. Our offers render through the JS SDK, so agents never see them.

**Solution:** one toggle in the Shopify app brands already have.
- **Offer block:** a static offer per brand, rendered by Shopify's servers (theme app extension plus metafields), so it's in the HTML every crawler reads.
- **Brand offers page:** one server-rendered page on the brand's domain, managed by Unloq (`brand.com/apps/unloq/offers`). It shows public offers to everyone, including AI crawlers, and personalised offers to recognised shoppers.

**Flywheel:** brands rank higher in AI answers → shoppers enter the Unloq network → we nudge them to install the plugin for personalised deals.

*Zero engineering for brands. Measurable through AI crawler hits and AI-referred sales.*

### Offer block vs offers page
| | Offer block (product pages) | Offers page (app proxy) |
|---|---|---|
| Rendered by | Shopify (Liquid) | **Unloq's server** |
| Calls our API? | No: Liquid reads metafields that we sync | **Yes**, live on every request |
| Freshness | as of the last sync | real time |
| Personalised? | No | Yes, for recognised shoppers |

Add schema.org `Offer` and member-pricing JSON-LD to both. Keep the JS widget on top for human shoppers.

### What the app proxy does
Shopify forwards `brand.com/apps/unloq/*` to our server and returns our response on the brand's domain:
```
shopper / crawler → brand.com/apps/unloq/offers
  → Shopify adds shop, path_prefix, timestamp, logged_in_customer_id, signature
  → Unloq server: verify the signature, query offers, render
  → Shopify serves the response as the brand's page
```
- **It gives us:** the brand's domain, routing, a signed store and customer context, and an optional native theme look if we return `Content-Type: application/liquid`.
- **It doesn't give us:** caching. Our uptime and latency become the page's, so cache offers for a minute or two and keep a fallback.
- **Cookies are stripped** from forwarded requests.

`shopify.app.toml`:
```toml
[app_proxy]
url     = "https://api.unloq.com/shopify/proxy"
prefix  = "apps"      # only apps | a | community | tools
subpath = "unloq"     # free text, e.g. "offers" → brand.com/apps/offers
```
- `shopify app deploy` turns it on for every store that has the app installed.
- Merchants can rename the path, so read `path_prefix` from the request.
- A brand that wants `brand.com/offers` can add a URL redirect.

To verify a request: sort every query parameter except `signature`, join them as `k=v` with no separator (multiple values joined by commas), HMAC-SHA256 the result with the app secret, compare it to `signature`, and reject stale timestamps. Check the current Shopify docs for the allowed prefixes and any required access scopes.

### Personalising the offers page
- **Recognise shoppers by:**
  - `logged_in_customer_id` (logged in to the store)
  - a **signed, expiring Unloq link** (`?u=<token>`) sent by SMS or WhatsApp
  - a phone number **with OTP** on the page
- **Never put a raw phone number in the URL.** Anyone could see anyone's offers, and URLs leak through logs, history, referrers and indexing (a DPDP problem).
- Personalised responses must use `noindex` + `Cache-Control: private, no-store`, with the canonical URL pointing to the public version.

### Can GEO deliver personalised offers?
No. Indexed content is served to everyone, crawlers carry no identity, and an AI answering a question can't map the asker to "their" page. Per-user pages would leak data and invite abuse.

**GEO is for discovery, and MCP is for personalisation.** The public page teases ("members get up to X%, see yours") and drives plugin installs or OTP. Personalised offers reach agents through:
1. the Unloq plugin (MCP)
2. agents browsing in the user's logged-in session
3. a signed link the user brings

### What to promise and what not to
- **Promise:** "AI-readable offers", plus an AI visibility report: crawler hits by user agent (GPTBot, OAI-SearchBot, ClaudeBot, PerplexityBot), AI referrals and conversions.
- **Don't promise:**
  - that agents will show the offer
  - personalisation through crawling
  - "no integration at all" (the offer block needs one toggle)
- **Avoid stale offers:** always include validity dates, and keep the public floor offer conservative.
