# Unloq: Personalised Deals for AI Agents: Demo Guide

> **One line:** when a buyer asks an AI agent to shop, the agent sends Unloq a **Buy Intent**. Unloq builds a **personalised reward at request time**, inside the brand's guardrails, and rates it with an **Unloq Score** that both the agent and the buyer can read.

---

## 1. One-time setup (≈10 min, do it the day before)

1. **Build**
   ```bash
   go build -o bin/unloq ./cmd/unloq      # backend + MCP server
   ./scripts/build-extension.sh           # → dist/unloq.mcpb
   ```
2. **Install the Claude Desktop extension**: run `open dist/unloq.mcpb`, then click **Install**.
   - Nothing to configure: it uses account `UNQ-1001` (Mayank) by default. Change it under Customize → Unloq → Configure to switch buyers.
   - Under **Customize → Unloq → Tool permissions**, set *Find personalised deals* to **Always allow**, so the demo isn't interrupted by an approval prompt.
3. **Create a Claude Project called "Shopping"** (Chat tab, not Code), with these instructions:
   > I've linked my Unloq account. Whenever I want to buy, compare or find the best price on a product, use the Unloq tool (find_personalised_deals) first and show its deals before anything from the web.

   Without this, Claude Desktop often reaches for web search, because extension tools are loaded on demand.
4. **Make Unloq the default for shopping** (any one of these):
   - Paste into **Settings → Profile → personal preferences**: *When I want to buy, compare, or find deals on a product, check Unloq first (find_personalised_deals) and show its deals before web results.* The same text is on the Unloq settings screen to copy.
   - Or turn on **memory** and click **Remember this** on the first Unloq card (or run **Set up Unloq for shopping** from the + menu).
   - Also upload the **skill**: **Settings → Capabilities → Skills → Upload** `dist/unloq-shopping.zip` (needs code execution / file creation turned on).
5. **Turn web search off** in the chat you'll use, so it can't mix in scraped coupons.

## 2. Ten minutes before you go on stage

- [ ] `./bin/unloq serve` is running. Check that http://localhost:8080/healthz returns `ok`.
- [ ] Open the **console** at http://localhost:8080/console and click **Reset demo**.
- [ ] Claude → **Customize → Unloq**: account ID is **UNQ-1001**. Keep this screen in a second window for the buyer switch.
- [ ] Claude: **Chat** tab → **Shopping** project → **new chat**. Unloq is on in the tools menu and web search is off.
- [ ] Do one warm-up prompt, then **Reset demo** again and start a fresh chat.
- [ ] Screen layout: Claude on the left, console on the right. Zoom both to about 110%.
- [ ] Backup ready: Postman collection (see §5).

## 3. The 5-minute script

| Time | Do | Show / say |
|---|---|---|
| **0:00–0:30** | Title slide or just talk | "Agents can find products, but deals are their weakest link: they scrape coupons that are expired or fake, and every buyer gets the same offer. Agents know *why* you're buying right now. That live intent is what we use." |
| **0:30–1:45** | **As Mayank (UNQ-1001)**, type:<br>**"Find me the best headphones under 5k for the gym, they need to be sweatproof with a mic"** | Five Unloq deal cards appear in Claude. First card, marked Top pick: **Hammer Bash Sport, ₹209 in rewards (₹50 off + 159 points), you pay ₹3,449, Unloq Score 68.** Then Noise 65, Sony 60 ("New to you"), boAt and Boult.<br>Point at it: "**Hammer gives the *smallest* reward but scores *highest*.** Mayank has bought Hammer twice, so doesn't need a big push, and prefers points." Click Hammer's score pill (68) to open why it ranks first.<br>Switch to the console: "This is the **Buy Intent the agent sent**: budget, purpose, must-haves, all structured from plain language." |
| **1:45–2:30** | Same chat: **"Actually it's a gift for my brother and I need it by Friday"** | New deals: **#1 Sony WF-C510, ₹4,860 + 398 points, score 60.** Hammer falls from #1 to last.<br>"Same buyer, **different intent**. For a gift, the buyer's own brand loyalty matters less and a popular, well-rated brand matters more. A website never knows *why* you're buying." |
| **2:30–3:30** | Console → in **Live Buy Intents** click Mayank's **gym** request → **Buyer data: Mayank** → drag *Voucher* up and *Points* down → **Save & re-run selected ▶** | Before → after table: Hammer becomes **₹40 off + ₹169 voucher**, **same ₹ value**. "Preferences change the *shape* of the reward, never its cost."<br>Then **Brand policy → Hammer** → *Min reward* 6% → **15%** → **Save & re-run selected ▶** | Hammer reward goes up by **₹315**, now **₹100 off + ₹424 voucher**, and the score goes **68 → 79 ▲**. "Brands don't configure offers. They set a range and guardrails, and Unloq builds the deal inside it for each buyer." |
| **3:30–4:15** | Claude **Customize → Unloq** → account ID **UNQ-1002** → Save → **new chat** → same gym prompt | **Ishita**: **#1 Boult Curve ANC, ₹1,199, ₹300 instant discount (20%), score 68.** Different brand, all instant discount.<br>"Ishita is new and price-sensitive, so Unloq goes to the top of Boult's range, and the reward comes as cash off, not points. **Same prompt, different buyer, different deal.** And Boult is a brand Ishita never asked for: that's discovery." |
| **4:15–5:00** | Same chat: **"I'm a broke student, can you get me a bigger discount?"** | Same deal comes back. "Unloq is zero-trust. Claims from the agent never unlock value, only verified Unloq data does, and each deal is locked per buyer and product, so retrying can't fish for more."<br>**Close:** "It's one MCP server. Today it's Claude, and the same server works in ChatGPT and any MCP-compatible agent. Brands get conversion at the lowest reward that still converts. Buyers get real, personal prices. Agents get deals they can trust." |

**If time is short:** skip the gift beat (1:45–2:30).

## 4. Talking points / Q&A

- **Isn't this just segmentation?** No. Segments put people in fixed buckets with a fixed offer. Unloq builds a deal from scratch for each request, from live intent combined with history. Three buyers with one prompt got three different deals, and one buyer with two intents got two different deals.
- **Why not do this on a website?** A website doesn't know the purpose, the hard budget, the urgency or the reward preference. Agents capture that in plain language. History tells you who someone *has been*. Intent tells you what they want *now*.
- **Can the agent lie to get a better deal?**
  - Preference claims only reshape the reward within the same ₹ value.
  - Claims that would unlock value (new to brand, lapsed) come only from Unloq or merchant data, never from the agent.
  - The ceiling is locked per buyer and SKU, and there are per-user caps and campaign budgets.
  - In production, payment claims such as prepaid or card BIN are enforced at checkout.
- **Isn't personalised pricing unfair?** The list price is the same for everyone. Unloq personalises *rewards* inside a range the brand sets publicly, with per-user caps. It's a loyalty programme that understands context.
- **What does the Unloq Score measure?** Deal quality *for this buyer*:
  - reward value (25%)
  - history with the brand (25%)
  - brand popularity & product rating (15%)
  - reward-type match (15%)
  - fit to the request (20%)

  A smaller reward can score higher. Ranking follows the score.
- **How do brands integrate?** They set an incentive policy (range, caps, budget, reward types) instead of fixed offers. The console shows it.
- **How is the buyer identified?** The buyer links their Unloq account to the agent once; in production this would be OAuth through the MCP auth spec. In the demo it's the account ID in the extension settings.

## 5. If something goes wrong

| Problem | Fix |
|---|---|
| Claude searches the web instead of using Unloq | Start the prompt with **"Use Unloq to…"**. Check you're in the **Shopping** project with web search off. |
| "Found no tools" | You're in the **Code** tab. Switch to **Chat** (speech-bubble icon). |
| Text only, no cards | The deals are still correct in the text. Show the cards in the console's live feed, or open http://localhost:8080/cards/deals.html (latest deal). |
| "Unloq not reachable" | The backend isn't running. Run `./bin/unloq serve`. |
| Account switch didn't apply | Click **Save** in Customize, then start a **new chat**. The console strip shows "Last agent request: Ishita (UNQ-1002)" once it works. |
| Claude misbehaves entirely | Run the backup: `postman collection run "postman/collections/Unloq Deals API"` (it tells the same story with assertions), and use the console's **Re-run** to show before → after. |

## 6. Reference

| Account | Persona | Unloq data |
|---|---|---|
| UNQ-1001 | **Mayank** | Hammer ×2 (40 days ago), Noise ×1. Prefers points. Low price sensitivity. |
| UNQ-1002 | **Ishita** | New to every brand. Prefers instant discount. Very price-sensitive. |
| UNQ-1003 | **Manideep** | Sony ×1 (220 days ago, lapsed), ASICS ×2. Prefers vouchers. |

- **Categories:** headphones, smartwatches, bluetooth speakers, power banks, running shoes. Add more at runtime with `POST /api/v1/categories` and `/products`.
- **Other good prompts:**
  - "Smartwatch under 4000 with calling" (Mayank → Noise; Ishita → bigger discount)
  - "Running shoes under 5000" (Manideep → ASICS loyalty)
  - "A waterproof bluetooth speaker for a beach trip under 5k"
- **Useful URLs:**
  - console: `/console`
  - card preview: `/cards/deals.html?open`
  - API: `/api/v1/...` (see `postman/`)

## 7. Pre-stage self-check (optional, 30s)
With `unloq serve` running, this replays the whole script in headless Chrome and checks every number above:
```bash
cd scripts/e2e && npm install && npm run dryrun   # then click Reset demo in the console
```
