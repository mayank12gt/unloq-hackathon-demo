const puppeteer = require("puppeteer-core");
const BASE = "http://localhost:8080";
const OUT = process.argv[2];
const api = (m, p, b, h = {}) => fetch(BASE + p, { method: m, headers: { "Content-Type": "application/json", ...h }, body: b && JSON.stringify(b) }).then((r) => r.json());
const GYM = { query: "best headphones under 5k for the gym", category: "headphones", budget_max: 5000, must_have: ["sweatproof", "mic"] };
const results = [];
const check = (name, ok, extra = "") => { results.push(ok); console.log(`${ok ? "PASS" : "FAIL"}  ${name} ${extra}`); };
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

(async () => {
  await api("POST", "/api/v1/demo/reset");
  await api("POST", "/api/v1/buy-intents", GYM, { "X-Unloq-User": "UNQ-1001", "X-Unloq-Source": "claude-desktop" });
  const browser = await puppeteer.launch({ executablePath: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: "new", args: ["--window-size=1440,1400"] });
  const page = await browser.newPage();
  await page.setViewport({ width: 1440, height: 1400 });
  const errors = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("dialog", (d) => d.accept());
  await page.goto(BASE + "/console");
  await page.waitForSelector(".fi");
  const top = await page.$eval("#cards .u-card .u-name", (e) => e.textContent);
  check("feed shows Priya's intent with Hammer on top", top === "Hammer Bash Sport", top);

  // 1. Persona edit: Priya prefers vouchers now -> Save & re-run
  await page.click("#toggleEditor");
  await page.waitForSelector("#pref_voucher");
  await page.$eval("#pref_voucher", (e) => { e.value = 1; e.dispatchEvent(new Event("input")); });
  await page.$eval("#pref_points", (e) => { e.value = 0; e.dispatchEvent(new Event("input")); });
  await page.click("#savePersonaRerun");
  await page.waitForSelector(".diff");
  await sleep(300);
  const chips = await page.$$eval("#cards .u-card.top .u-chip", (els) => els.map((e) => e.className + ":" + e.textContent));
  check("persona edit + re-run: Hammer reward becomes voucher-led", chips.some((c) => c.includes("voucher")), JSON.stringify(chips));
  await page.screenshot({ path: OUT + "/e2e-persona.png" });

  // 2. Brand policy: raise Hammer min to 15% -> re-run shows reward up
  await page.click("#toggleEditor");
  await page.$eval("#minPct", (e) => { e.value = 15; e.dispatchEvent(new Event("input")); });
  await page.click("#savePolicyRerun");
  await sleep(800);
  const diffText = await page.$eval(".diff", (e) => e.innerText);
  check("policy edit + re-run: diff shows reward increase", diffText.includes("▲"), diffText.split("\n").find((l) => l.includes("Hammer")) || "");
  await page.screenshot({ path: OUT + "/e2e-policy.png" });

  // 3. Buyer-data selector opens Rahul's editor (no identity override)
  await page.click('#personaSeg button[data-id="rahul"]');
  await sleep(200);
  const editing = await page.$eval("#personaEditor h3", (e) => e.textContent);
  const active = await api("GET", "/api/v1/demo/active-persona");
  check("selector edits Rahul's data without overriding identity", editing.includes("Rahul") && !active.override, editing);

  // 4. Claude switches account to UNQ-1002 -> console shows it came from Rahul
  await api("POST", "/api/v1/buy-intents", GYM, { "X-Unloq-User": "UNQ-1002", "X-Unloq-Source": "claude-desktop" });
  await sleep(2600);
  const head = await page.$eval(".detail-head b", (e) => e.textContent);
  const resolve = await page.$eval("#resolve", (e) => e.innerText);
  check("new request from account UNQ-1002 shows as Rahul", head === "Rahul" && resolve.includes("Rahul (UNQ-1002)"), resolve);
  await page.screenshot({ path: process.argv[2] + "/e2e-strip.png", clip: { x: 0, y: 0, width: 1440, height: 420 } });

  // 5. Weights: brand affinity 0 -> saves
  await page.$eval("#w_score_brand_affinity", (e) => { e.value = 0; e.dispatchEvent(new Event("input")); });
  await page.click("#saveW");
  await sleep(300);
  const w = await api("GET", "/api/v1/config/weights");
  check("weights saved from sliders", w.score.brand_affinity === 0 && w.score.reward_value === 0.25);

  // 6. Reset
  await page.click("#reset");
  await sleep(800);
  const after = await api("GET", "/api/v1/demo/state");
  check("reset restores seed", after.active_persona === "" && after.weights.score.brand_affinity === 0.25);

  check("no JS errors", errors.length === 0, errors.join(" | "));
  await browser.close();
  process.exit(results.every(Boolean) ? 0 : 1);
})().catch((e) => { console.error(e); process.exit(1); });
