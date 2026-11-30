// Package engine compiles a personalised incentive for each candidate product
// at request time and scores it with the Unloq Score. It is pure: all state
// (catalogue, buyer, weights, session ceilings) comes in through Input.
package engine

import (
	"crypto/sha1"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"sort"
	"time"

	"unloq/internal/model"
)

const (
	DefaultLimit      = 5
	MaxLimit          = 6
	OverBudgetStretch = 1.10 // consider products up to 10% over budget
	DealValidity      = 24 * time.Hour
)

// Guardrail identifiers reported back to the caller.
const (
	GuardPerUserCap     = "per_user_cap"
	GuardBrandBudget    = "brand_budget"
	GuardSessionCeil    = "session_ceiling"
	GuardFitToBudget    = "discount_fitted_to_budget"
	GuardPrefNotOffered = "preferred_reward_not_offered"
)

type Input struct {
	Categories []model.Category
	Brands     map[string]model.Brand
	Products   []model.Product
	Persona    model.Persona
	Weights    model.Weights
	// Sessions: productID -> this buyer's session state (anchor, negotiated
	// value, rounds). Without negotiation the anchor is a hard ceiling, so
	// retries can't fish for a bigger deal.
	Sessions map[string]model.Session
	Now      time.Time
}

type candidate struct {
	product      model.Product
	brand        model.Brand
	featureRatio float64
}

// Generate runs the full pipeline for one Buy Intent. intent.ID must be set.
func Generate(in Input, intent model.BuyIntent) model.DealResult {
	res := model.DealResult{
		IntentID:    intent.ID,
		Source:      intent.Source,
		User:        model.UserRef{ID: in.Persona.ID, Name: in.Persona.Name, AccountID: in.Persona.AccountID},
		Intent:      intent,
		Deals:       []model.Deal{},
		GeneratedAt: in.Now,
	}

	cat := ResolveCategory(in.Categories, intent)
	if cat == nil {
		res.Notes = append(res.Notes, fmt.Sprintf("Could not match %q to a category Unloq covers.", firstNonEmpty(intent.Category, intent.Query)))
		res.Summary = "No Unloq deals found: category not covered."
		res.GuardrailsApplied = []string{}
		return res
	}
	res.ResolvedCategory = cat.ID
	mustHave := NormalizeFeatures(cat, intent.MustHave)
	res.Intent.MustHave = mustHave
	stated := NormalizeRewardPreferences(intent.RewardPreference)
	res.Intent.RewardPreference = toStrings(stated)
	if len(stated) == 0 {
		res.Intent.RewardPreference = nil
	}

	cands, notes := selectCandidates(in, cat, intent, mustHave)
	res.Notes = append(res.Notes, notes...)

	userPref := effectivePreference(in.Persona, stated, nil)

	var deals []model.Deal
	for _, c := range cands {
		if d, ok := buildDeal(in, res.Intent, c, userPref); ok {
			deals = append(deals, d)
		}
	}

	// Best deal per brand, ranked by Unloq Score (tie-break: cheaper final price).
	sort.SliceStable(deals, func(i, j int) bool {
		if deals[i].UnloqScore.Total != deals[j].UnloqScore.Total {
			return deals[i].UnloqScore.Total > deals[j].UnloqScore.Total
		}
		return deals[i].FinalPriceINR < deals[j].FinalPriceINR
	})
	limit := intent.Limit
	if limit <= 0 {
		limit = DefaultLimit
	}
	limit = min(limit, MaxLimit)
	seenBrand := map[string]bool{}
	guards := map[string]bool{}
	for _, d := range deals {
		if seenBrand[d.Brand.ID] {
			continue
		}
		seenBrand[d.Brand.ID] = true
		d.Rank = len(res.Deals) + 1
		for _, g := range d.GuardrailsApplied {
			guards[g] = true
		}
		res.Deals = append(res.Deals, d)
		if len(res.Deals) == limit {
			break
		}
	}
	res.GuardrailsApplied = sortedKeys(guards)
	res.Summary = summarize(res)
	return res
}

func selectCandidates(in Input, cat *model.Category, intent model.BuyIntent, mustHave []string) ([]candidate, []string) {
	var notes []string
	maxDays := maxDeliveryDays(intent.Urgency)
	var pool []candidate
	for _, p := range in.Products {
		if p.CategoryID != cat.ID {
			continue
		}
		b, ok := in.Brands[p.BrandID]
		if !ok || !b.Policy.Active || b.Policy.BudgetRemainingINR() <= 0 {
			continue
		}
		if intent.BudgetMaxINR > 0 && p.PriceINR > intent.BudgetMaxINR*OverBudgetStretch {
			continue
		}
		if intent.BudgetMinINR > 0 && p.PriceINR < intent.BudgetMinINR {
			continue
		}
		if maxDays > 0 && p.DeliveryDays > maxDays {
			continue
		}
		pool = append(pool, candidate{product: p, brand: b, featureRatio: featureRatio(p, mustHave)})
	}
	if len(mustHave) == 0 {
		return pool, notes
	}
	// Strict: every must-have. Relax progressively if nothing qualifies.
	for _, threshold := range []float64{1, 0.5, 0.01} {
		var out []candidate
		for _, c := range pool {
			if c.featureRatio >= threshold {
				out = append(out, c)
			}
		}
		if len(out) > 0 {
			if threshold < 1 {
				notes = append(notes, "No product matched every must-have; showing the closest matches.")
			}
			return out, notes
		}
	}
	if len(pool) > 0 {
		notes = append(notes, "No product matched the requested features; showing the best alternatives.")
	}
	return pool, notes
}

func featureRatio(p model.Product, mustHave []string) float64 {
	if len(mustHave) == 0 {
		return 1
	}
	have := map[string]bool{}
	for _, f := range p.Features {
		have[f] = true
	}
	n := 0
	for _, f := range mustHave {
		if have[f] {
			n++
		}
	}
	return float64(n) / float64(len(mustHave))
}

// buyerFacts derives value-unlocking facts from Unloq data only — never from
// what the agent claims.
type buyerFacts struct {
	history  model.BrandHistory
	newTo    float64
	lapsed   float64
	loyalty  float64
	affinity float64
}

func factsFor(p model.Persona, brandID string) buyerFacts {
	h := p.BrandHistory[brandID]
	f := buyerFacts{history: h}
	if h.Orders == 0 {
		f.newTo = 1
		return f
	}
	if h.DaysSinceLastOrder > 180 {
		f.lapsed = 1
	} else {
		recency := 1.0
		if h.DaysSinceLastOrder > 90 {
			recency = 0.6
		}
		f.loyalty = math.Min(1, float64(h.Orders)/3) * recency
	}
	recency := 0.4
	switch {
	case h.DaysSinceLastOrder <= 90:
		recency = 1
	case h.DaysSinceLastOrder <= 180:
		recency = 0.7
	}
	f.affinity = math.Min(1, 0.4+0.2*float64(h.Orders)) * recency
	return f
}

func buildDeal(in Input, intent model.BuyIntent, c candidate, userPref map[model.RewardType]float64) (model.Deal, bool) {
	p, b, pol := c.product, c.brand, c.brand.Policy
	w := in.Weights
	facts := factsFor(in.Persona, b.ID)

	// 1. Need: how far into the brand's range this buyer must be pushed to convert.
	nf := model.NeedFactors{
		NewToBrand:       facts.newTo,
		Lapsed:           facts.lapsed,
		Loyalty:          facts.loyalty,
		PriceSensitivity: clamp01(in.Persona.PriceSensitivity),
		Urgency:          urgencyLevel(intent.Urgency),
	}
	if intent.BudgetMaxINR > 0 {
		nf.BudgetPressure = clamp01((p.PriceINR/intent.BudgetMaxINR - 0.7) / 0.4)
	}
	nf.Need = round2(clamp01(w.Need.Base +
		w.Need.NewToBrand*nf.NewToBrand +
		w.Need.PriceSensitivity*nf.PriceSensitivity +
		w.Need.BudgetPressure*nf.BudgetPressure +
		w.Need.Lapsed*nf.Lapsed -
		w.Need.Loyalty*nf.Loyalty -
		w.Need.Urgency*nf.Urgency))

	// 2. Reward value inside the brand range, then hard guardrails.
	pct := pol.MinPct + (pol.MaxPct-pol.MinPct)*nf.Need
	value := p.PriceINR * pct / 100
	var guards []string
	if pol.PerUserCapINR > 0 && value > pol.PerUserCapINR {
		value, guards = pol.PerUserCapINR, append(guards, GuardPerUserCap)
	}
	if rem := pol.BudgetRemainingINR(); value > rem {
		value, guards = rem, append(guards, GuardBrandBudget)
	}
	room := negotiationRoom(pol, in.Persona)
	neg := &model.Negotiation{Enabled: room > 0, AnchorINR: math.Floor(value)}
	if s, ok := in.Sessions[p.ID]; ok {
		value, guards = negotiate(pol, p, intent, s, room, value, guards, neg)
	}

	// Over-budget products qualify only if an instant discount can bring them under.
	floor := 0.0
	if intent.BudgetMaxINR > 0 && p.PriceINR > intent.BudgetMaxINR {
		floor = math.Ceil((p.PriceINR-intent.BudgetMaxINR)/10) * 10
		if !pol.Allows(model.RewardDiscount) || floor > value {
			return model.Deal{}, false
		}
		guards = append(guards, GuardFitToBudget)
	}

	// 3. Shape the reward to the buyer's preference within the same rupee value.
	stated := NormalizeRewardPreferences(intent.RewardPreference)
	if len(stated) > 0 && !slices.ContainsFunc(stated, pol.Allows) {
		guards = append(guards, GuardPrefNotOffered)
	}
	mixPref := effectivePreference(in.Persona, stated, pol.AllowedTypes)
	components := mix(value, floor, mixPref, pol, b.Name)
	reward := model.Reward{Components: components}
	discount := 0.0
	for _, c := range components {
		reward.TotalValueINR += c.ValueINR
		if c.Type == model.RewardDiscount {
			discount = c.ValueINR
		}
	}
	if reward.TotalValueINR <= 0 {
		return model.Deal{}, false
	}
	reward.Percent = round1(reward.TotalValueINR / p.PriceINR * 100)
	final := p.PriceINR - discount

	// 4. Unloq Score.
	score := scoreDeal(w.Score, intent, p, b, facts, reward, final, c.featureRatio, userPref)

	d := model.Deal{
		DealID:  dealID(intent.ID, p.ID),
		Brand:   model.BrandRef{ID: b.ID, Name: b.Name},
		Product: model.ProductRef{ID: p.ID, Name: p.Name, CategoryID: p.CategoryID, PriceINR: p.PriceINR, Rating: p.Rating, DeliveryDays: p.DeliveryDays, Features: p.Features, ImageURL: p.ImageURL},
		Reward:  reward, FinalPriceINR: final, UnloqScore: score,
		Discovered:        !mentionedBrand(intent, b),
		NewToYou:          facts.newTo == 1,
		GuardrailsApplied: guards,
		Need:              nf,
		Negotiation:       neg,
		ValidUntil:        in.Now.Add(DealValidity),
	}
	d.CTAURL = fmt.Sprintf("%s/checkout?product=%s&unloq_deal=%s", b.Website, p.ID, d.DealID)
	d.Why = explain(in.Persona, intent, d, facts, userPref)
	return d, true
}

// effectivePreference returns normalised weights over `allowed` (or all types
// when nil). A preference stated in the live intent dominates stored history.
func effectivePreference(p model.Persona, stated []model.RewardType, allowed []model.RewardType) map[model.RewardType]float64 {
	types := allowed
	if types == nil {
		types = model.AllRewardTypes
	}
	base := map[model.RewardType]float64{}
	sum := 0.0
	for _, t := range types {
		base[t] = math.Max(0, p.RewardPref[t])
		sum += base[t]
	}
	if sum == 0 {
		for _, t := range types {
			base[t] = 1
		}
		sum = float64(len(types))
	}
	for t := range base {
		base[t] /= sum
	}
	// Stated types share 80% of the weight equally, so asking for a mix
	// ("vouchers and a discount") yields both components.
	var ok []model.RewardType
	for _, t := range stated {
		if _, in := base[t]; in {
			ok = append(ok, t)
		}
	}
	if len(ok) > 0 {
		for t := range base {
			base[t] *= 0.2
		}
		for _, t := range ok {
			base[t] += 0.8 / float64(len(ok))
		}
	}
	return base
}

const minComponentShare = 0.2

// mix splits `value` across allowed reward types. Discount is at least `floor`.
// Tiny slivers are folded into the dominant type so deals stay readable.
func mix(value, floor float64, pref map[model.RewardType]float64, pol model.IncentivePolicy, brandName string) []model.RewardComponent {
	alloc := map[model.RewardType]float64{}
	for t, w := range pref {
		alloc[t] = value * w
	}
	if floor > 0 && alloc[model.RewardDiscount] < floor {
		rest := value - floor
		others := 0.0
		for t, w := range pref {
			if t != model.RewardDiscount {
				others += w
			}
		}
		alloc[model.RewardDiscount] = floor
		for t, w := range pref {
			if t == model.RewardDiscount {
				continue
			}
			if others > 0 {
				alloc[t] = rest * w / others
			} else {
				alloc[model.RewardDiscount] += rest
			}
		}
	}
	// Fold slivers (but never the budget-fitting discount floor).
	var dominant model.RewardType
	for _, t := range model.AllRewardTypes {
		if alloc[t] > alloc[dominant] || dominant == "" && alloc[t] > 0 {
			dominant = t
		}
	}
	for _, t := range model.AllRewardTypes {
		if t == dominant || alloc[t] == 0 {
			continue
		}
		if alloc[t] < value*minComponentShare && !(t == model.RewardDiscount && floor > 0) {
			alloc[dominant] += alloc[t]
			alloc[t] = 0
		}
	}
	// Round each component down to ₹10, then hand the rounding leftover to the
	// dominant component so the deal never drops below the brand's floor.
	rounded := map[model.RewardType]float64{}
	sum := 0.0
	for _, t := range model.AllRewardTypes {
		v := math.Floor(alloc[t]/10) * 10
		if t == model.RewardDiscount && floor > 0 && v < floor {
			v = floor
		}
		rounded[t] = v
		sum += v
	}
	if left := math.Floor(value) - sum; left > 0 && dominant != "" {
		rounded[dominant] += left
	}
	var out []model.RewardComponent
	for _, t := range model.AllRewardTypes {
		v := rounded[t]
		if v <= 0 {
			continue
		}
		c := model.RewardComponent{Type: t, ValueINR: v}
		switch t {
		case model.RewardDiscount:
			c.Label = fmt.Sprintf("₹%s instant discount", inr(v))
		case model.RewardVoucher:
			c.Label = fmt.Sprintf("₹%s voucher", inr(v))
		case model.RewardPoints:
			pv := pol.PointValueINR
			if pv <= 0 {
				pv = 1
			}
			c.Points = int(math.Floor(v / pv))
			c.ValueINR = float64(c.Points) * pv
			c.Label = fmt.Sprintf("%s %s points (worth ₹%s)", inr(float64(c.Points)), brandName, inr(c.ValueINR))
		}
		out = append(out, c)
	}
	return out
}

func scoreDeal(w model.ScoreWeights, intent model.BuyIntent, p model.Product, b model.Brand, f buyerFacts,
	r model.Reward, final, featRatio float64, userPref map[model.RewardType]float64) model.UnloqScore {

	s := model.ScoreParts{
		RewardValue:   clamp01(r.TotalValueINR / p.PriceINR / 0.20),
		BrandAffinity: f.affinity,
		Popularity:    clamp01(0.6*b.Popularity + 0.4*clamp01((p.Rating-3)/2)),
	}
	if intent.IsGift {
		// Buying for someone else: the buyer's own brand history matters less,
		// broad popularity matters more.
		s.BrandAffinity *= 0.3
		w.Popularity *= 1.5
	}
	maxPref := 0.0
	for _, v := range userPref {
		maxPref = math.Max(maxPref, v)
	}
	if maxPref > 0 && r.TotalValueINR > 0 {
		for _, c := range r.Components {
			s.PreferenceMatch += c.ValueINR / r.TotalValueINR * userPref[c.Type] / maxPref
		}
	}
	s.PreferenceMatch = clamp01(s.PreferenceMatch)
	budgetFit := 1.0
	if intent.BudgetMaxINR > 0 && final > intent.BudgetMaxINR {
		budgetFit = 0
	}
	s.IntentFit = 0.6*featRatio + 0.4*budgetFit

	total := w.RewardValue + w.BrandAffinity + w.Popularity + w.PreferenceMatch + w.IntentFit
	if total <= 0 {
		return model.UnloqScore{Signals: roundParts(s, round2)}
	}
	contrib := model.ScoreParts{
		RewardValue:     100 * w.RewardValue * s.RewardValue / total,
		BrandAffinity:   100 * w.BrandAffinity * s.BrandAffinity / total,
		Popularity:      100 * w.Popularity * s.Popularity / total,
		PreferenceMatch: 100 * w.PreferenceMatch * s.PreferenceMatch / total,
		IntentFit:       100 * w.IntentFit * s.IntentFit / total,
	}
	sum := contrib.RewardValue + contrib.BrandAffinity + contrib.Popularity + contrib.PreferenceMatch + contrib.IntentFit
	return model.UnloqScore{Total: int(math.Round(sum)), Breakdown: roundParts(contrib, round1), Signals: roundParts(s, round2)}
}

// A full-strength case closes half the remaining room, so each further ask
// moves less and the reward approaches, but never passes, the room's ceiling.
const negotiationStepShare = 0.5

// negotiate applies the session rules to a fresh base value for a product the
// buyer has already been offered in this session.
//
//   - The anchor (first offer, from Unloq data only) caps the base: retries
//     can't ratchet the reward up by themselves.
//   - Value won in negotiation is kept for the rest of the session.
//   - If the brand has negotiation on and the new request makes a stronger case
//     (see negotiationStrength), the reward moves towards
//     anchor × (1 + room/100), room = min(brand room, buyer room), never past the per-user cap, the brand's budget or
//     its max %.
func negotiate(pol model.IncentivePolicy, p model.Product, intent model.BuyIntent, s model.Session,
	room, value float64, guards []string, neg *model.Negotiation) (float64, []string) {

	neg.AnchorINR, neg.Round = s.AnchorINR, s.Rounds
	start := math.Min(value, s.CurrentINR)
	if s.Rounds > 0 {
		start = s.CurrentINR
	}
	if value > start {
		guards = append(guards, GuardSessionCeil)
	}
	value = start
	neg.UpliftINR = math.Max(0, value-s.AnchorINR)

	if room <= 0 {
		return value, guards
	}
	ceil := s.AnchorINR * (1 + room/100)
	if pol.PerUserCapINR > 0 {
		ceil = math.Min(ceil, pol.PerUserCapINR)
	}
	ceil = math.Min(ceil, pol.BudgetRemainingINR())
	ceil = math.Min(ceil, p.PriceINR*pol.MaxPct/100)
	neg.CeilingINR = math.Floor(ceil)

	strength := negotiationStrength(intent, s, p.PriceINR-s.CurrentINR)
	if strength <= 0 || ceil <= value {
		return value, guards
	}
	value += (ceil - value) * negotiationStepShare * strength
	neg.Round = s.Rounds + 1
	neg.Strength = round2(strength)
	neg.UpliftINR = math.Max(0, math.Floor(value)-s.AnchorINR)
	return value, guards
}

// negotiationRoom is the % above the first offer this buyer may negotiate
// with this brand: the lower of the brand's room and the buyer's own room
// (0 when the brand has negotiation off).
func negotiationRoom(pol model.IncentivePolicy, persona model.Persona) float64 {
	if !pol.NegotiationEnabled {
		return 0
	}
	return math.Max(0, math.Min(pol.NegotiationPct, persona.NegotiationRoomPct))
}

// negotiationStrength scores (0–1) how strong a case the new request makes,
// from structured signals only. Asking is required; free text never counts.
//
//	asks for a better deal (or names a competing price)  0.4
//	competing price below what they'd pay now            up to 0.4 (full at 10% cheaper)
//	budget tighter than in the previous request          0.2
func negotiationStrength(intent model.BuyIntent, s model.Session, payingNow float64) float64 {
	if !intent.AsksBetterDeal && intent.CompetingPriceINR <= 0 {
		return 0
	}
	st := 0.4
	if c := intent.CompetingPriceINR; c > 0 && payingNow > 0 && c < payingNow {
		st += 0.4 * clamp01((payingNow-c)/payingNow/0.10)
	}
	if intent.BudgetMaxINR > 0 && s.LastBudgetINR > 0 && intent.BudgetMaxINR < s.LastBudgetINR {
		st += 0.2
	}
	return clamp01(st)
}

func dealID(intentID, productID string) string {
	h := sha1.Sum([]byte(intentID + "|" + productID))
	return "dl_" + hex.EncodeToString(h[:])[:10]
}

// ---------- small helpers ----------

func clamp01(x float64) float64 { return math.Max(0, math.Min(1, x)) }
func round1(x float64) float64  { return math.Round(x*10) / 10 }
func round2(x float64) float64  { return math.Round(x*100) / 100 }

func roundParts(p model.ScoreParts, r func(float64) float64) model.ScoreParts {
	return model.ScoreParts{RewardValue: r(p.RewardValue), BrandAffinity: r(p.BrandAffinity), Popularity: r(p.Popularity), PreferenceMatch: r(p.PreferenceMatch), IntentFit: r(p.IntentFit)}
}

func firstNonEmpty(ss ...string) string {
	for _, s := range ss {
		if s != "" {
			return s
		}
	}
	return ""
}

func sortedKeys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// inr formats a rupee amount with Indian digit grouping (1,23,456).
func inr(v float64) string {
	n := int64(math.Round(v))
	neg := n < 0
	if neg {
		n = -n
	}
	s := fmt.Sprintf("%d", n)
	if len(s) > 3 {
		head, tail := s[:len(s)-3], s[len(s)-3:]
		var parts []string
		for len(head) > 2 {
			parts = append([]string{head[len(head)-2:]}, parts...)
			head = head[:len(head)-2]
		}
		if head != "" {
			parts = append([]string{head}, parts...)
		}
		s = ""
		for _, p := range parts {
			s += p + ","
		}
		s += tail
	}
	if neg {
		s = "-" + s
	}
	return s
}
