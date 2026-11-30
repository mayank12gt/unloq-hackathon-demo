/* Unloq deal cards renderer (Beautiful UI style), shared by the MCP App and
   the Unloq console/chat.
   Usage: UnloqDealCards.render(el, dealResult, { openLink(url), onResize(), theme: "light"|"dark" }) */
(function (global) {
  "use strict";

  const inr = (n) => "₹" + Math.round(n).toLocaleString("en-IN");
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  // Muted, deterministic brand avatar colours.
  const PALETTE = ["#e08a3c", "#2f6fec", "#1f7a5f", "#8b5cf6", "#d9485f", "#0e9f9a", "#c2410c", "#4f46e5", "#a16207", "#be185d", "#0369a1", "#15803d"];
  const brandColor = (id) => PALETTE[[...String(id)].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7) % PALETTE.length];

  const FACTORS = [
    ["reward_value", "Reward value"],
    ["brand_affinity", "Your history with the brand"],
    ["popularity", "Brand popularity & rating"],
    ["preference_match", "Matches how you like rewards"],
    ["intent_fit", "Fits your request"],
  ];

  const ICON_CHECK = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M3.5 8.5l3 3 6-7" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  const ICON_CHEVRON = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M6 4l4 4-4 4" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  const ICON_ARROW = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M4 12L12 4M6 4h6v6" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';

  function level(score) {
    if (score >= 65) return { bars: 3, color: "var(--u-green)", label: "Great deal for you" };
    if (score >= 55) return { bars: 2, color: "var(--u-accent)", label: "Good deal for you" };
    return { bars: 1, color: "var(--u-orange)", label: "Fair deal" };
  }
  function meter(score) {
    const l = level(score);
    return `<span class="u-meter" aria-hidden="true">${[0, 1, 2].map((i) => `<i style="background:${i < l.bars ? l.color : "var(--u-line-strong)"}"></i>`).join("")}</span>`;
  }
  function chip(c) {
    const text = c.type === "points" ? `${Number(c.points || c.value_inr).toLocaleString("en-IN")} points`
      : c.type === "voucher" ? `${inr(c.value_inr)} voucher` : `${inr(c.value_inr)} off now`;
    return `<span class="u-chip ${esc(c.type)} num">${esc(text)}</span>`;
  }
  function rewardShort(d) {
    return (d.reward.components || []).map((c) => c.type === "points" ? `${Number(c.points).toLocaleString("en-IN")} pts`
      : c.type === "voucher" ? `${inr(c.value_inr)} voucher` : `${inr(c.value_inr)} off`).join(" + ");
  }
  const loyal = (d) => (d.why || []).some((w) => /ordered from/i.test(w));

  function hero(d) {
    const discount = (d.reward.components || []).find((c) => c.type === "discount");
    const tags = [
      d.rank === 1 ? `<span class="u-pill accent">Top pick</span>` : `<span class="u-pill">#${d.rank}</span>`,
      `<span class="u-entity"><span class="u-avatar" style="background:${brandColor(d.brand.id)}">${esc(d.brand.name.charAt(0).toUpperCase())}</span>${esc(d.brand.name)}</span>`,
      d.new_to_you ? `<span class="u-pill">New to you</span>` : "",
      loyal(d) ? `<span class="u-pill">You've bought before</span>` : "",
    ].join("");
    const s = d.unloq_score || {};
    const factors = FACTORS.map(([k, label]) => {
      const sig = Math.round(((s.signals || {})[k] || 0) * 100);
      const pts = ((s.breakdown || {})[k] || 0);
      return `<div class="u-factor"><span>${label}</span><div class="u-bar"><b style="width:${sig}%"></b></div><span class="mono">+${pts.toFixed(0)}</span></div>`;
    }).join("");
    const days = d.product.delivery_days;
    return {
      body: `<div class="u-eyebrow">${tags}</div>
        <div class="u-title">${esc(d.product.name)}</div>
        <div class="u-meta num">★ ${Number(d.product.rating).toFixed(1)} · Delivers in ${days} day${days === 1 ? "" : "s"}</div>
        <div class="u-price num"><span class="u-now">${inr(d.final_price)}</span>${discount ? `<span class="u-was">${inr(d.product.price_inr)}</span>` : ""}<span class="u-pay">you pay</span></div>
        <div class="u-rewards">${(d.reward.components || []).map(chip).join("")}<span class="u-total mono">= ${inr(d.reward.total_value_inr)} · ${d.reward.percent}%</span></div>
        ${d.why && d.why[0] ? `<p class="u-why">${esc(d.why[0])}.</p>` : ""}`,
      panel: `<p class="u-label">Why this Unloq Score</p>${factors}
        <ul class="u-reasons">${(d.why || []).slice(1).map((w) => `<li>${ICON_CHECK}<span>${esc(w)}</span></li>`).join("")}</ul>`,
      footer: `<span class="u-score">${meter(s.total || 0)}<b class="num">${s.total || 0}</b><span class="u-score-label">Unloq Score · ${level(s.total || 0).label}</span></span>`,
    };
  }

  function altRow(d, i) {
    const s = (d.unloq_score || {}).total || 0;
    const tag = d.new_to_you ? " <span>· New to you</span>" : "";
    return `<button type="button" class="u-alt" data-i="${i}" aria-label="Show ${esc(d.product.name)}">
      ${meter(s)}<span class="u-alt-name">${esc(d.product.name)}${tag}</span>
      <span class="u-alt-price num">${inr(d.final_price)} · ${esc(rewardShort(d))}</span>
      <span class="u-alt-score mono">${s}</span>${ICON_CHEVRON}</button>`;
  }

  function render(root, result, opts) {
    opts = opts || {};
    const open = opts.openLink || ((u) => window.open(u, "_blank", "noopener"));
    const resize = () => opts.onResize && opts.onResize();
    const theme = opts.theme || (global.matchMedia && global.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
    const shell = (inner) => `<div class="unloq${theme === "dark" ? " dark" : ""}">${inner}</div>`;

    if (!result) {
      root.innerHTML = shell(`<div class="u-card"><div class="u-loading"><span class="u-dots"><i></i><i></i><i></i></span>Building your Unloq deals…</div></div>`);
      return;
    }
    const deals = result.deals || [];
    const intent = result.intent || {};
    const name = (result.user && result.user.name) || "you";
    const ctx = [intent.purpose || intent.category || "", intent.budget_max ? `under ${inr(intent.budget_max)}` : ""].filter(Boolean).join(" · ");
    const head = `<div class="u-head"><span class="u-logo">U</span><span class="u-head-title">Unloq <span>· for ${esc(name)}</span></span><span class="u-head-ctx">${esc(ctx)}</span></div>`;

    if (!deals.length) {
      const notes = (result.notes || []).map(esc).join(" ");
      root.innerHTML = shell(`<div class="u-card">${head}<div class="u-empty">${esc(result.summary || "No Unloq deals match right now.")} ${notes}</div></div>`);
      return;
    }

    let sel = 0, expanded = false;
    const until = new Date(deals[0].valid_until).toLocaleString("en-IN", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });

    function draw(swap) {
      const d = deals[sel];
      const h = hero(d);
      const others = deals.map((x, i) => [x, i]).filter(([, i]) => i !== sel);
      root.innerHTML = shell(`<div class="u-card" role="group" aria-label="Unloq deals">
        ${head}
        <div class="u-hero${swap ? " swap" : ""}">${h.body}</div>
        <div class="u-expand${expanded ? " open" : ""}"><div><div class="u-panel">${h.panel}</div></div></div>
        <div class="u-footer">${h.footer}<span class="u-actions">
          <button type="button" class="u-btn" data-act="why" aria-expanded="${expanded}">Why</button>
          <button type="button" class="u-btn primary" data-act="cta">Get deal ${ICON_ARROW}</button></span></div>
        ${others.length ? `<div class="u-others"><p class="u-label">Other deals for you</p>${others.map(([x, i]) => altRow(x, i)).join("")}</div>` : ""}
      </div>
      <p class="u-caption">Rewards generated for you by Unloq just now and already applied · valid until ${esc(until)}</p>`);
      if (root.firstElementChild.querySelector(".u-card")) root.firstElementChild.querySelector(".u-card").style.animation = swap ? "none" : "";
      root.querySelector('[data-act="why"]').onclick = (e) => {
        expanded = !expanded;
        root.querySelector(".u-expand").classList.toggle("open", expanded);
        e.currentTarget.setAttribute("aria-expanded", String(expanded));
        setTimeout(resize, 320); resize();
      };
      root.querySelector('[data-act="cta"]').onclick = () => open(d.cta_url);
      root.querySelectorAll(".u-alt").forEach((b) => b.onclick = () => { sel = +b.dataset.i; draw(true); resize(); });
    }
    draw(false);
    resize();
  }

  global.UnloqDealCards = { render };
})(window);
