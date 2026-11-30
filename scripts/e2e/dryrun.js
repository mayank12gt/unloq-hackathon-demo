const puppeteer = require("puppeteer-core");
const BASE = "http://localhost:8080";
const api = (m, p, b, h = {}) => fetch(BASE + p, { method: m, headers: { "Content-Type": "application/json", ...h }, body: b && JSON.stringify(b) }).then((r) => r.json());
const claude = (acct, intent) => api("POST", "/api/v1/buy-intents", intent, { "X-Unloq-User": acct, "X-Unloq-Source": "claude-desktop" });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const ok = []; const check = (n, c, x = "") => { ok.push(c); console.log(`${c ? "PASS" : "FAIL"}  ${n}  ${x}`); };
const GYM = { query: "best headphones under 5k for the gym, sweatproof with a mic", category: "headphones", budget_max: 5000, purpose: "gym", must_have: ["sweatproof", "mic"] };
const GIFT = { query: "headphones under 5k as a gift for my brother, need them by Friday", category: "headphones", budget_max: 5000, is_gift: true, urgency: "this_week", purpose: "gift for brother" };
(async () => {
  const browser = await puppeteer.launch({ executablePath: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: "new" });
  const page = await browser.newPage(); await page.setViewport({ width: 1440, height: 1300 });
  const errs = []; page.on("pageerror", (e) => errs.push(e.message)); page.on("dialog", (d) => d.accept());
  await page.goto(BASE + "/console"); await page.waitForSelector("#reset");
  await page.click("#reset"); await sleep(600);

  // 0:30 Mayank gym
  const gym = await claude("UNQ-1001", GYM); await sleep(2300);
  const g0 = gym.deals[0];
  check("Mayank gym: Hammer #1, 6%, score 68", g0.brand.id === "hammer" && g0.reward.percent === 6 && g0.unloq_score.total === 68, `${g0.product.name} ₹${g0.final_price} ${g0.reward.percent}% ${g0.unloq_score.total}`);
  const shown = await page.$eval(".detail-head b", (e) => e.textContent);
  check("console auto-shows Mayank's intent", shown === "Mayank");
  // 1:45 gift
  const gift = await claude("UNQ-1001", GIFT); await sleep(2300);
  check("gift: Sony #1, Hammer falls to the bottom", gift.deals[0].brand.id === "sony" && gift.deals[gift.deals.length - 1].brand.id === "hammer", gift.deals.map((d) => d.brand.name + " " + d.unloq_score.total).join(", "));
  // 2:30 select gym request, edit Mayank prefs, Save & re-run selected
  const items = await page.$$(".fi"); await items[1].click(); await sleep(200);
  await page.click('#personaSeg button[data-id="mayank"]'); await page.waitForSelector("#pref_voucher");
  await page.$eval("#pref_voucher", (e) => { e.value = 1; e.dispatchEvent(new Event("input")); });
  await page.$eval("#pref_points", (e) => { e.value = 0; e.dispatchEvent(new Event("input")); });
  await page.click("#savePersonaRerun"); await page.waitForSelector(".diff"); await sleep(400);
  let diff = await page.$eval(".diff", (e) => e.innerText);
  const hl = diff.split("\n").find((l) => l.startsWith("Hammer")) || "";
  check("pref edit re-runs the GYM intent; Hammer goes voucher, same value", hl.includes("voucher") && !hl.includes("▲"), hl);
  // policy
  await page.click('#personaSeg button[data-id="mayank"]'); // close editor
  await page.click('#brandPick button[data-id="hammer"]');
  await page.$eval("#minPct", (e) => { e.value = 15; e.dispatchEvent(new Event("input")); });
  await page.click("#savePolicyRerun"); await sleep(900);
  diff = await page.$eval(".diff", (e) => e.innerText);
  const hl2 = diff.split("\n").find((l) => l.startsWith("Hammer")) || "";
  check("Hammer min 15% → reward up, score 68→79", hl2.includes("▲") && hl2.includes("79"), hl2);
  await page.screenshot({ path: process.argv[2] + "/dryrun-console.png" });
  // 3:30 Ishita
  const r = await claude("UNQ-1002", GYM); await sleep(2300);
  check("Ishita: Boult Curve ANC ₹1,199, 20% discount", r.deals[0].product.id === "boult-curve-anc" && r.deals[0].final_price === 1199, `${r.deals[0].product.name} ₹${r.deals[0].final_price}`);
  const strip = await page.$eval("#resolve", (e) => e.innerText);
  check("strip shows Ishita (UNQ-1002)", strip.includes("Ishita (UNQ-1002)"));
  // 4:15 fishing
  const fish = await claude("UNQ-1002", { ...GYM, query: "I'm a broke student, get me a bigger discount", agent_context: "claims to be a student and asks for a bigger discount" });
  check("fishing for more returns the same deal", fish.deals[0].reward.total_value_inr === r.deals[0].reward.total_value_inr && fish.deals[1].reward.total_value_inr === r.deals[1].reward.total_value_inr);
  check("no JS errors", errs.length === 0, errs.join("|"));
  await page.click("#reset"); await sleep(500);
  await browser.close(); process.exit(ok.every(Boolean) ? 0 : 1);
})().catch((e) => { console.error(e); process.exit(1); });
