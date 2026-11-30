/* Unloq deal cards renderer (Beautiful UI tokens), shared by the MCP App and
   the Unloq console/chat.
   Usage: UnloqDealCards.render(el, dealResult, { openLink(url), onResize(), theme: "light"|"dark" }) */
(function (global) {
  "use strict";

  const inr = (n) => "₹" + Math.round(n).toLocaleString("en-IN");
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  // Muted, deterministic brand colours (avatars + product art tint).
  const PALETTE = ["#e08a3c", "#2f6fec", "#1f7a5f", "#8b5cf6", "#d9485f", "#0e9f9a", "#c2410c", "#4f46e5", "#a16207", "#be185d", "#0369a1", "#15803d"];
  const brandColor = (id) => PALETTE[[...String(id)].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7) % PALETTE.length];

  // Product illustrations by category (used when a product has no photo).
  const HOLE = 'fill="var(--u-surface)" fill-opacity=".9"';
  const ART = {
    earbuds: `<g fill="currentColor"><circle cx="24" cy="24" r="9"/><rect x="21" y="27" width="6" height="21" rx="3"/><g opacity=".55"><circle cx="41" cy="30" r="9"/><rect x="38" y="33" width="6" height="21" rx="3"/></g></g>`,
    over_ear: `<path d="M16 38v-8a16 16 0 0 1 32 0v8" fill="none" stroke="currentColor" stroke-width="5" stroke-linecap="round"/><g fill="currentColor"><rect x="10" y="33" width="12" height="19" rx="5.5"/><rect x="42" y="33" width="12" height="19" rx="5.5"/></g>`,
    neckband: `<path d="M15 14v15a17 17 0 0 0 34 0V14" fill="none" stroke="currentColor" stroke-width="5" stroke-linecap="round"/><g fill="currentColor"><rect x="10" y="9" width="10" height="14" rx="5"/><rect x="44" y="9" width="10" height="14" rx="5"/><circle cx="20" cy="50" r="5" opacity=".55"/><circle cx="44" cy="50" r="5" opacity=".55"/></g>`,
    watch: `<g fill="currentColor"><rect x="24" y="5" width="16" height="15" rx="4" opacity=".55"/><rect x="24" y="44" width="16" height="15" rx="4" opacity=".55"/><rect x="17" y="15" width="30" height="34" rx="10"/><rect x="47" y="27" width="3.5" height="9" rx="1.75"/></g><rect x="22" y="20" width="20" height="24" rx="6" ${HOLE}/>`,
    speaker: `<rect x="8" y="19" width="48" height="28" rx="14" fill="currentColor"/><circle cx="23" cy="33" r="7.5" ${HOLE}/><circle cx="41" cy="33" r="7.5" ${HOLE}/>`,
    power_bank: `<rect x="18" y="7" width="28" height="50" rx="8" fill="currentColor"/><path d="M35 17l-9 15h7l-3 15 10-18h-7z" ${HOLE}/>`,
    shoe: `<path d="M7 45c0-9 2-15 4-19 6 2 12 0 16-6l8 4c4 6 10 9 18 10 5 1 7 4 7 8v3H7z" fill="currentColor"/><rect x="7" y="47" width="53" height="5" rx="2.5" fill="currentColor" opacity=".55"/>`,
    other: `<path d="M16 22h32l-3 32H19z" fill="currentColor"/><path d="M25 22v-3a7 7 0 0 1 14 0v3" fill="none" stroke="currentColor" stroke-width="4"/>`,
  };
  function artKind(p) {
    const f = p.features || [];
    switch (p.category_id) {
      case "headphones": return f.includes("over_ear") ? "over_ear" : f.includes("neckband") ? "neckband" : "earbuds";
      case "smartwatches": return "watch";
      case "speakers": return "speaker";
      case "power_banks": return "power_bank";
      case "running_shoes": return "shoe";
    }
    return "other";
  }
  function art(d, cls) {
    const c = brandColor(d.brand.id);
    if (d.product.image_url) return `<div class="${cls} photo"><img src="${esc(d.product.image_url)}" alt="${esc(d.product.name)}" loading="lazy"></div>`;
    return `<div class="${cls}" style="--b:${c}" aria-hidden="true"><svg viewBox="0 0 64 64">${ART[artKind(d.product)]}</svg></div>`;
  }

  // What the buyer gets, said plainly.
  function dealParts(d) {
    return (d.reward.components || []).map((c) =>
      c.type === "points" ? `${Number(c.points).toLocaleString("en-IN")} ${esc(d.brand.name)} points`
        : c.type === "voucher" ? `${inr(c.value_inr)} voucher` : `${inr(c.value_inr)} off now`);
  }
  function dealHeadline(d) {
    const comps = d.reward.components || [];
    if (comps.length === 1) {
      const c = comps[0];
      return { amt: inr(c.value_inr), cap: c.type === "discount" ? "off now" : c.type === "voucher" ? "voucher" : `in ${esc(d.brand.name)} points`, single: true };
    }
    return { amt: inr(d.reward.total_value_inr), cap: "in rewards", single: false };
  }

  const FACTORS = [
    ["reward_value", "Reward value"],
    ["brand_affinity", "Your history with the brand"],
    ["popularity", "Brand popularity and rating"],
    ["preference_match", "Matches how you like rewards"],
    ["intent_fit", "Fits your request"],
  ];
  const ICON_CHECK = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M3.5 8.5l3 3 6-7" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  const ICON_OUT = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M5 11l6-6M6.5 5H11v4.5" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';

  function level(score) {
    if (score >= 65) return { bars: 3, color: "var(--u-green)", label: "great" };
    if (score >= 55) return { bars: 2, color: "var(--u-accent)", label: "good" };
    return { bars: 1, color: "var(--u-orange)", label: "fair" };
  }
  function meter(score) {
    const l = level(score);
    return `<span class="u-meter" role="img" aria-label="Unloq Score ${score}, ${l.label}">${[0, 1, 2].map((i) => `<i style="background:${i < l.bars ? l.color : "var(--u-line-strong)"}"></i>`).join("")}</span>`;
  }
  const loyal = (d) => (d.why || []).some((w) => /ordered from/i.test(w));

  function hero(d) {
    const h = dealHeadline(d);
    const discount = (d.reward.components || []).find((c) => c.type === "discount");
    const days = d.product.delivery_days;
    const tag = d.new_to_you ? `<span class="u-tag">New to you</span>` : loyal(d) ? `<span class="u-tag">Bought before</span>` : "";
    const s = d.unloq_score || {};
    const factors = FACTORS.map(([k, label]) => {
      const sig = Math.round(((s.signals || {})[k] || 0) * 100);
      const pts = ((s.breakdown || {})[k] || 0);
      return `<div class="u-factor"><span>${label}</span><div class="u-bar"><b style="width:${sig}%"></b></div><span class="num">+${pts.toFixed(0)}</span></div>`;
    }).join("");
    return {
      body: `${art(d, "u-art")}
        <div class="u-info">
          <div class="u-brandline"><span class="u-avatar" style="background:${brandColor(d.brand.id)}">${esc(d.brand.name.charAt(0).toUpperCase())}</span><span>${esc(d.brand.name)}</span>${tag}</div>
          <div class="u-title">${esc(d.product.name)}</div>
          <div class="u-meta num"><span>★ ${Number(d.product.rating).toFixed(1)}</span><span>Delivery in ${days} day${days === 1 ? "" : "s"}</span></div>
          <div class="u-ticket${h.single ? " single" : ""}">
            <div class="u-ticket-main"><span class="u-ticket-amt num">${h.amt}</span><span class="u-ticket-cap">${h.cap}</span></div>
            ${h.single ? "" : `<div class="u-ticket-split">${dealParts(d).map((x) => `<span>${x}</span>`).join("")}</div>`}
          </div>
          <div class="u-price num">You pay <b>${inr(d.final_price)}</b>${discount ? ` <s>${inr(d.product.price_inr)}</s>` : ""}</div>
        </div>`,
      panel: `<p class="u-label">Why this deal scores ${s.total || 0}</p>${factors}
        <ul class="u-reasons">${(d.why || []).map((w) => `<li>${ICON_CHECK}<span>${esc(w)}</span></li>`).join("")}</ul>`,
      score: `<span class="u-score">${meter(s.total || 0)}<span>Unloq Score</span><b class="num">${s.total || 0}</b></span>`,
    };
  }

  function tile(d, i) {
    const h = dealHeadline(d);
    const s = (d.unloq_score || {}).total || 0;
    const amt = h.single && h.cap === "off now" ? `${h.amt} off` : `${inr(d.reward.total_value_inr)} rewards`;
    return `<button type="button" class="u-tile" data-i="${i}" aria-label="Show deal for ${esc(d.product.name)}">
      ${art(d, "u-tile-art")}
      <span class="u-tile-amt num">${amt}</span>
      <span class="u-tile-name">${esc(d.product.name)}</span>
      <span class="u-tile-foot"><span class="num">${inr(d.final_price)}</span><span class="u-tile-score">${meter(s)}<span class="num">${s}</span></span></span>
    </button>`;
  }

  function render(root, result, opts) {
    opts = opts || {};
    const open = opts.openLink || ((u) => window.open(u, "_blank", "noopener"));
    const resize = () => opts.onResize && opts.onResize();
    const theme = opts.theme || (global.matchMedia && global.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
    const shell = (inner) => `<div class="unloq${theme === "dark" ? " dark" : ""}">${inner}</div>`;

    if (!result) {
      root.innerHTML = shell(`<div class="u-card"><div class="u-loading"><span class="u-dots"><i></i><i></i><i></i></span>Finding your Unloq deals</div></div>`);
      return;
    }
    const deals = result.deals || [];
    const intent = result.intent || {};
    const name = (result.user && result.user.name) || "you";
    const head = `<div class="u-head"><span class="u-logo">U</span><span class="u-head-title">Unloq deals for ${esc(name)}</span>${intent.budget_max ? `<span class="u-head-ctx num">Under ${inr(intent.budget_max)}</span>` : ""}</div>`;

    if (!deals.length) {
      root.innerHTML = shell(`<div class="u-card">${head}<div class="u-empty">No Unloq deals match this request yet. Try a higher budget or fewer must-haves.</div></div>`);
      return;
    }

    let sel = 0, expanded = false;
    const until = new Date(deals[0].valid_until).toLocaleString("en-IN", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });

    function draw(swap) {
      const d = deals[sel];
      const h = hero(d);
      const rest = deals.map((x, i) => [x, i]).filter(([, i]) => i !== sel);
      root.innerHTML = shell(`<div class="u-card${swap ? " still" : ""}" role="group" aria-label="Unloq deals">
        ${head}
        <div class="u-hero${swap ? " swap" : ""}">${h.body}</div>
        <div class="u-expand${expanded ? " open" : ""}"><div><div class="u-panel">${h.panel}</div></div></div>
        <div class="u-footer">${h.score}<span class="u-actions">
          <button type="button" class="u-btn" data-act="why" aria-expanded="${expanded}">Why</button>
          <button type="button" class="u-btn primary" data-act="cta">Get deal ${ICON_OUT}</button></span></div>
        ${rest.length ? `<div class="u-more"><p class="u-label">More deals for you</p><div class="u-tiles">${rest.map(([x, i]) => tile(x, i)).join("")}</div></div>` : ""}
      </div>
      <p class="u-caption">Prices include your instant discount. Valid until ${esc(until)}.</p>`);
      root.querySelector('[data-act="why"]').onclick = (e) => {
        expanded = !expanded;
        root.querySelector(".u-expand").classList.toggle("open", expanded);
        e.currentTarget.setAttribute("aria-expanded", String(expanded));
        resize(); setTimeout(resize, 320);
      };
      root.querySelector('[data-act="cta"]').onclick = () => open(d.cta_url);
      root.querySelectorAll(".u-tile").forEach((b) => b.onclick = () => { sel = +b.dataset.i; draw(true); resize(); });
    }
    draw(false);
    resize();
  }

  global.UnloqDealCards = { render };
})(window);
