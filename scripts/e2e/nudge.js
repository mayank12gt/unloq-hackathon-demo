const puppeteer = require("puppeteer-core");
const OUT = process.argv[2];
(async () => {
  await fetch("http://localhost:8080/api/v1/demo/reset", { method: "POST" });
  const b = await puppeteer.launch({ executablePath: "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", headless: "new", args: ["--allow-file-access-from-files"] });
  const p = await b.newPage(); await p.setViewport({ width: 760, height: 760, deviceScaleFactor: 2 });
  const errs = []; p.on("pageerror", (e) => errs.push(e.message));
  await p.goto("file://" + __dirname + "/host.html"); await new Promise((r) => setTimeout(r, 2500));
  const frame = p.frames().find((f) => f.url().includes("/cards/deals.html"));
  const banner = await frame.$eval(".u-nudge-text", (e) => e.textContent).catch(() => null);
  console.log(banner ? "PASS  banner shown: " + banner : "FAIL  no banner");
  await p.screenshot({ path: OUT + "/nudge-before.png" });
  await frame.click('[data-nudge="yes"]'); await new Promise((r) => setTimeout(r, 600));
  const msgs = await p.evaluate(() => window.__msgs);
  const text = msgs[0] && (msgs[0].content.text || (msgs[0].content[0] || {}).text);
  console.log(msgs.length === 1 && msgs[0].role === "user" && /check Unloq first/.test(text) ? "PASS  ui/message sent: " + text.slice(0, 70) + "…" : "FAIL  ui/message: " + JSON.stringify(msgs));
  const after = await frame.$eval(".u-nudge-text", (e) => e.textContent);
  console.log(/Asked Claude to remember/.test(after) ? "PASS  confirmation: " + after.trim() : "FAIL  confirmation: " + after);
  await p.screenshot({ path: OUT + "/nudge-after.png" });
  // second request for the same account: no banner
  await p.reload(); await new Promise((r) => setTimeout(r, 2500));
  const f2 = p.frames().find((f) => f.url().includes("/cards/deals.html"));
  console.log((await f2.$(".u-nudge")) ? "FAIL  banner shown twice" : "PASS  no banner on second request");
  console.log("JS errors:", errs.length ? errs : "none");
  await b.close();
})();
