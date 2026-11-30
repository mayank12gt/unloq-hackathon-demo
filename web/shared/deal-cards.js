/* Unloq deal cards renderer (Beautiful UI tokens), shared by the MCP App and
   the Unloq console/chat. Renders 4-5 equal deal cards in a scrollable rail.
   Usage: UnloqDealCards.render(el, dealResult, { openLink(url), onResize(), theme: "light"|"dark" }) */
(function (global) {
  "use strict";

  const inr = (n) => "₹" + Math.round(n).toLocaleString("en-IN");
  const esc = (s) => String(s ?? "").replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

  // Muted, deterministic brand colours for the illustrated fallback.
  const PALETTE = ["#e08a3c", "#2f6fec", "#1f7a5f", "#8b5cf6", "#d9485f", "#0e9f9a", "#c2410c", "#4f46e5", "#a16207", "#be185d", "#0369a1", "#15803d"];
  const brandColor = (id) => PALETTE[[...String(id)].reduce((a, c) => (a * 31 + c.charCodeAt(0)) >>> 0, 7) % PALETTE.length];

  // Illustrations, used only when a product has no photo.
  const HOLE = 'fill="var(--u-surface)" fill-opacity=".9"';
  const ART = {
    earbuds: `<g fill="currentColor"><circle cx="24" cy="24" r="9"/><rect x="21" y="27" width="6" height="21" rx="3"/><g opacity=".55"><circle cx="41" cy="30" r="9"/><rect x="38" y="33" width="6" height="21" rx="3"/></g></g>`,
    over_ear: `<path d="M16 38v-8a16 16 0 0 1 32 0v8" fill="none" stroke="currentColor" stroke-width="5" stroke-linecap="round"/><g fill="currentColor"><rect x="10" y="33" width="12" height="19" rx="5.5"/><rect x="42" y="33" width="12" height="19" rx="5.5"/></g>`,
    neckband: `<path d="M15 14v15a17 17 0 0 0 34 0V14" fill="none" stroke="currentColor" stroke-width="5" stroke-linecap="round"/><g fill="currentColor"><rect x="10" y="9" width="10" height="14" rx="5"/><rect x="44" y="9" width="10" height="14" rx="5"/></g>`,
    watch: `<g fill="currentColor"><rect x="24" y="5" width="16" height="15" rx="4" opacity=".55"/><rect x="24" y="44" width="16" height="15" rx="4" opacity=".55"/><rect x="17" y="15" width="30" height="34" rx="10"/></g><rect x="22" y="20" width="20" height="24" rx="6" ${HOLE}/>`,
    speaker: `<rect x="8" y="19" width="48" height="28" rx="14" fill="currentColor"/><circle cx="23" cy="33" r="7.5" ${HOLE}/><circle cx="41" cy="33" r="7.5" ${HOLE}/>`,
    power_bank: `<rect x="18" y="7" width="28" height="50" rx="8" fill="currentColor"/><path d="M35 17l-9 15h7l-3 15 10-18h-7z" ${HOLE}/>`,
    shoe: `<path d="M7 45c0-9 2-15 4-19 6 2 12 0 16-6l8 4c4 6 10 9 18 10 5 1 7 4 7 8v3H7z" fill="currentColor"/>`,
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
  function photoSrc(url) {
    if (!url) return "";
    if (url.startsWith("img:")) return (global.UNLOQ_IMAGES || {})[url.slice(4)] || "";
    return url;
  }
  function photo(d) {
    const src = photoSrc(d.product.image_url);
    if (src) return `<img src="${esc(src)}" alt="" loading="lazy">`;
    return `<div class="u-art" style="--b:${brandColor(d.brand.id)}" aria-hidden="true"><svg viewBox="0 0 64 64">${ART[artKind(d.product)]}</svg></div>`;
  }

  // The deal, said plainly: one big number and one supporting line.
  function deal(d) {
    const comps = d.reward.components || [];
    const word = (c) => c.type === "points" ? `${Number(c.points).toLocaleString("en-IN")} points`
      : c.type === "voucher" ? `${inr(c.value_inr)} voucher` : `${inr(c.value_inr)} off`;
    if (comps.length === 1) {
      const c = comps[0];
      if (c.type === "discount") return { amt: inr(c.value_inr), cap: "off now", line: "Applied at checkout" };
      if (c.type === "voucher") return { amt: inr(c.value_inr), cap: "voucher", line: "For your next order" };
      return { amt: Number(c.points).toLocaleString("en-IN"), cap: "points", line: `Worth ${inr(c.value_inr)} at ${esc(d.brand.name)}` };
    }
    return { amt: inr(d.reward.total_value_inr), cap: "in rewards", line: comps.map(word).join(" + ") };
  }

  const FACTORS = [
    ["reward_value", "Reward value"],
    ["brand_affinity", "Your brand history"],
    ["popularity", "Popularity and rating"],
    ["preference_match", "Reward type you like"],
    ["intent_fit", "Fits your request"],
  ];
  const ICON_CHECK = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M3.5 8.5l3 3 6-7" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  const ICON_X = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8" stroke="currentColor" stroke-width="1.7" stroke-linecap="round"/></svg>';
  const ICON_PREV = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M10 4L6 8l4 4" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>';
  const ICON_NEXT = '<svg width="12" height="12" viewBox="0 0 16 16" fill="none" aria-hidden="true"><path d="M6 4l4 4-4 4" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round"/></svg>';

  function level(score) {
    if (score >= 65) return { bars: 3, color: "var(--u-green)", label: "great" };
    if (score >= 55) return { bars: 2, color: "var(--u-accent)", label: "good" };
    return { bars: 1, color: "var(--u-orange)", label: "fair" };
  }
  const meter = (score) => {
    const l = level(score);
    return `<span class="u-meter" aria-hidden="true">${[0, 1, 2].map((i) => `<i style="background:${i < l.bars ? l.color : "var(--u-line-strong)"}"></i>`).join("")}</span>`;
  };
  // Circular Unloq Score: ring filled to the score, coloured by level.
  const ring = (score) => {
    const r = 21, c = 2 * Math.PI * r, f = Math.max(0, Math.min(100, score)) / 100;
    return `<svg class="u-ring" viewBox="0 0 48 48" aria-hidden="true"><circle cx="24" cy="24" r="${r}" fill="none" stroke="var(--u-line-strong)" stroke-width="3.5"/>
      <circle cx="24" cy="24" r="${r}" fill="none" stroke="${level(score).color}" stroke-width="3.5" stroke-linecap="round"
        stroke-dasharray="${(c * f).toFixed(1)} ${c.toFixed(1)}" transform="rotate(-90 24 24)"/></svg>`;
  };
  const loyal = (d) => (d.why || []).some((w) => /ordered from/i.test(w));

  function card(d, i) {
    const x = deal(d);
    const discount = (d.reward.components || []).find((c) => c.type === "discount");
    const s = (d.unloq_score || {}).total || 0;
    const tag = d.new_to_you ? `<span class="u-tag">New to you</span>` : loyal(d) ? `<span class="u-tag">Bought before</span>` : "";
    return `<article class="u-deal" role="listitem" data-i="${i}">
      <div class="u-photo">${photo(d)}
        ${i === 0 ? `<span class="u-top">Top pick</span>` : ""}
        <button type="button" class="u-score" data-why="${i}" aria-expanded="false" aria-label="Unloq Score ${s} out of 100, ${level(s).label}. Show why" title="Unloq Score: tap to see why">
          ${ring(s)}<span class="u-score-num num">${s}</span><span class="u-score-cap">score</span>
        </button>
      </div>
      <div class="u-body">
        <div class="u-brand"><span>${esc(d.brand.name)}</span>${tag}</div>
        <div class="u-name">${esc(d.product.name)}</div>
        <div class="u-coupon">
          <div class="u-coupon-top"><span class="u-amt num">${x.amt}</span><span class="u-cap">${x.cap}</span></div>
          <div class="u-coupon-line num">${x.line}</div>
        </div>
        <div class="u-pay num">You pay <b>${inr(d.final_price)}</b>${discount ? ` <s>${inr(d.product.price_inr)}</s>` : ""}</div>
      </div>
      <div class="u-foot"><button type="button" class="u-btn primary u-get" data-cta="${i}">Get deal</button></div>
      <div class="u-why" role="region" aria-label="Why this deal scores ${s}" hidden>${why(d)}</div>
    </article>`;
  }

  function why(d) {
    const s = d.unloq_score || {};
    const factors = FACTORS.map(([k, label]) => {
      const sig = Math.round(((s.signals || {})[k] || 0) * 100);
      const pts = ((s.breakdown || {})[k] || 0);
      return `<div class="u-factor"><div class="u-factor-row"><span>${label}</span><span class="num">+${pts.toFixed(0)}</span></div><div class="u-bar"><b style="width:${sig}%"></b></div></div>`;
    }).join("");
    return `<div class="u-why-head"><span class="u-why-title">Unloq Score <b class="num">${s.total || 0}</b></span>
        <button type="button" class="u-x" data-close aria-label="Close">${ICON_X}</button></div>
      <div class="u-factors">${factors}</div>
      <ul class="u-reasons">${(d.why || []).map((w) => `<li>${ICON_CHECK}<span>${esc(w)}</span></li>`).join("")}</ul>`;
  }

  function render(root, result, opts) {
    opts = opts || {};
    const open = opts.openLink || ((u) => window.open(u, "_blank", "noopener"));
    const resize = () => opts.onResize && opts.onResize();
    const theme = opts.theme || (global.matchMedia && global.matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light");
    const shell = (inner) => `<div class="unloq${theme === "dark" ? " dark" : ""}">${inner}</div>`;

    if (!result) {
      root.innerHTML = shell(`<div class="u-frame"><div class="u-loading"><span class="u-dots"><i></i><i></i><i></i></span>Finding your Unloq deals</div></div>`);
      return;
    }
    const deals = result.deals || [];
    const intent = result.intent || {};
    const name = (result.user && result.user.name) || "you";
    const nav = deals.length > 2 ? `<span class="u-nav"><button type="button" class="u-navbtn" data-nav="-1" aria-label="Previous deals">${ICON_PREV}</button><button type="button" class="u-navbtn" data-nav="1" aria-label="More deals">${ICON_NEXT}</button></span>` : "";
    const head = `<div class="u-head"><span class="u-logo">U</span><span class="u-head-title">${deals.length ? `${deals.length} Unloq deals for ${esc(name)}` : `Unloq deals for ${esc(name)}`}</span>
      ${intent.budget_max ? `<span class="u-head-ctx num">Under ${inr(intent.budget_max)}</span>` : ""}${nav}</div>`;

    if (!deals.length) {
      root.innerHTML = shell(`<div class="u-frame">${head}<div class="u-empty">No Unloq deals match this request yet. Try a higher budget or fewer must-haves.</div></div>`);
      return;
    }
    // One-time offer to make Unloq the default for shopping. Only where the host
    // can post a message into the chat (opts.onRemember); never automatic.
    const host = opts.hostName || "your assistant";
    const ob = result.onboarding;
    const nudge = ob && ob.remember && opts.onRemember ? `<div class="u-nudge" role="region" aria-label="Make Unloq your default">
        <span class="u-nudge-text">Want ${esc(host)} to check Unloq automatically whenever you shop?</span>
        <span class="u-nudge-actions"><button type="button" class="u-btn" data-nudge="no">Not now</button>
        <button type="button" class="u-btn primary" data-nudge="yes">Remember this</button></span></div>` : "";
    const until = new Date(deals[0].valid_until).toLocaleString("en-IN", { day: "numeric", month: "short", hour: "numeric", minute: "2-digit" });
    root.innerHTML = shell(`<div class="u-frame">
        ${head}
        <div class="u-rail" role="list" aria-label="Unloq deals">${deals.map(card).join("")}</div>
        ${nudge}
      </div>
      <p class="u-caption">Prices include your instant discount. Valid until ${esc(until)}.</p>`);

    const rail = root.querySelector(".u-rail");

    const syncNav = () => {
      const prev = root.querySelector('[data-nav="-1"]'), next = root.querySelector('[data-nav="1"]');
      if (!prev) return;
      prev.parentElement.hidden = rail.scrollWidth <= rail.clientWidth + 4;
      prev.disabled = rail.scrollLeft < 4;
      next.disabled = rail.scrollLeft + rail.clientWidth > rail.scrollWidth - 4;
    };
    rail.addEventListener("scroll", syncNav, { passive: true });
    root.querySelectorAll("[data-nav]").forEach((b) => b.onclick = () => {
      const step = (rail.querySelector(".u-deal") || {}).offsetWidth || 200;
      rail.scrollBy({ left: +b.dataset.nav * (step + 10) * 2, behavior: "smooth" });
    });
    setTimeout(syncNav, 0);
    if (global.ResizeObserver) new ResizeObserver(syncNav).observe(rail);

    // Clicking a card's score flips that card to show why; one open at a time.
    const setOpen = (i) => {
      root.querySelectorAll(".u-deal").forEach((c) => {
        const on = +c.dataset.i === i;
        c.classList.toggle("on", on);
        c.querySelector(".u-why").hidden = !on;
        c.querySelector("[data-why]").setAttribute("aria-expanded", String(on));
      });
      resize();
    };
    root.querySelectorAll("[data-why]").forEach((b) => b.onclick = () => {
      const i = +b.dataset.why;
      setOpen(b.getAttribute("aria-expanded") === "true" ? -1 : i);
    });
    root.querySelectorAll("[data-close]").forEach((b) => b.onclick = () => setOpen(-1));
    const nudgeEl = root.querySelector(".u-nudge");
    if (nudgeEl) {
      nudgeEl.querySelector('[data-nudge="no"]').onclick = () => { nudgeEl.remove(); resize(); };
      nudgeEl.querySelector('[data-nudge="yes"]').onclick = async (e) => {
        e.currentTarget.disabled = true;
        const ok = await Promise.resolve(opts.onRemember(ob.message)).catch(() => false);
        nudgeEl.innerHTML = ok
          ? `<span class="u-nudge-text">${ICON_CHECK} Asked ${esc(host)} to remember. Next time just ask about a product.</span>`
          : `<span class="u-nudge-text">Couldn't send it automatically. Tell ${esc(host)}: “${esc(ob.message)}”</span>`;
        nudgeEl.classList.add("done");
        resize();
      };
    }
    root.querySelectorAll("[data-cta]").forEach((b) => b.onclick = () => open(deals[+b.dataset.cta].cta_url));
    resize();
  }

  global.UnloqDealCards = { render };
})(window);
