package service

import (
	"testing"

	"unloq/data"
	"unloq/internal/model"
	"unloq/internal/store"
)

func newSvc(t *testing.T) *DealService {
	t.Helper()
	s, err := store.New(data.SeedJSON)
	if err != nil {
		t.Fatal(err)
	}
	return New(s)
}

var gym = model.BuyIntent{Query: "best headphones under 5k for the gym", Category: "headphones", BudgetMaxINR: 5000, MustHave: []string{"sweatproof", "mic"}, Source: "test"}

func hammer(r model.DealResult) *model.Deal {
	for i := range r.Deals {
		if r.Deals[i].Brand.ID == "hammer" {
			return &r.Deals[i]
		}
	}
	return nil
}

func TestIdentityResolution(t *testing.T) {
	svc := newSvc(t)
	r, _ := svc.Generate(gym, "UNQ-1002") // Ishita's account id
	if r.User.ID != "ishita" {
		t.Fatalf("account id should resolve to ishita, got %s", r.User.ID)
	}
	if err := svc.Store.SetActivePersona("manideep"); err != nil {
		t.Fatal(err)
	}
	r, _ = svc.Generate(gym, "UNQ-1002")
	if r.User.ID != "manideep" {
		t.Fatalf("demo override should win, got %s", r.User.ID)
	}
	_ = svc.Store.SetActivePersona("")
	r, _ = svc.Generate(gym, "unknown")
	if r.User.ID != "mayank" {
		t.Fatalf("unknown identity should fall back to default, got %s", r.User.ID)
	}
}

func TestRetryCannotRaiseReward(t *testing.T) {
	svc := newSvc(t)
	first, _ := svc.Generate(gym, "mayank")
	h1 := hammer(first)
	// Same buyer retries with a tighter budget, which would normally raise need.
	tight := gym
	tight.BudgetMaxINR = 3600
	second, _ := svc.Generate(tight, "mayank")
	h2 := hammer(second)
	if h1 == nil || h2 == nil {
		t.Fatal("expected hammer in both")
	}
	if h2.Reward.TotalValueINR > h1.Reward.TotalValueINR {
		t.Errorf("retry raised reward %v -> %v", h1.Reward.TotalValueINR, h2.Reward.TotalValueINR)
	}
}

func TestPersonaEditThenRerun(t *testing.T) {
	svc := newSvc(t)
	first, _ := svc.Generate(gym, "mayank")
	p, _ := svc.Store.FindPersona("mayank")
	p.RewardPref = map[model.RewardType]float64{model.RewardVoucher: 0.8, model.RewardPoints: 0.1, model.RewardDiscount: 0.1}
	if _, err := svc.Store.UpdatePersona("mayank", p); err != nil {
		t.Fatal(err)
	}
	before, after, err := svc.Rerun(first.IntentID)
	if err != nil {
		t.Fatal(err)
	}
	if before.IntentID != first.IntentID || after.IntentID == first.IntentID {
		t.Error("rerun should return original and a new intent id")
	}
	if db, da := dominantType(hammer(before)), dominantType(hammer(after)); db != model.RewardPoints || da != model.RewardVoucher {
		t.Errorf("dominant reward should move points -> voucher, got %s -> %s", db, da)
	}
	if feed := svc.Store.Feed(0); len(feed) != 2 || feed[0].RerunOf != first.IntentID {
		t.Errorf("feed should record rerun, got %d entries", len(feed))
	}
}

func TestPolicyEditThenRerun(t *testing.T) {
	svc := newSvc(t)
	first, _ := svc.Generate(gym, "mayank")
	b, _ := svc.Store.Brand("hammer")
	pol := b.Policy
	pol.MinPct, pol.MaxPct = 12, 25
	if _, err := svc.Store.UpdatePolicy("hammer", pol); err != nil {
		t.Fatal(err)
	}
	_, after, _ := svc.Rerun(first.IntentID)
	if hammer(after).Reward.TotalValueINR <= hammer(first).Reward.TotalValueINR {
		t.Error("policy change should raise hammer reward despite session lock")
	}
}

func TestResetRestoresSeed(t *testing.T) {
	svc := newSvc(t)
	_, _ = svc.Generate(gym, "mayank")
	_ = svc.Store.SetActivePersona("ishita")
	if err := svc.Store.Reset(); err != nil {
		t.Fatal(err)
	}
	if svc.Store.ActivePersona() != "" || len(svc.Store.Feed(0)) != 0 {
		t.Error("reset should clear override and feed")
	}
}

func TestValidation(t *testing.T) {
	svc := newSvc(t)
	if _, err := svc.Generate(model.BuyIntent{}, ""); err == nil {
		t.Error("empty intent should fail")
	}
}

func dominantType(d *model.Deal) model.RewardType {
	var best model.RewardType
	v := 0.0
	for _, c := range d.Reward.Components {
		if c.ValueINR > v {
			best, v = c.Type, c.ValueINR
		}
	}
	return best
}

func TestOnboardingOfferedOncePerAccountFromAgents(t *testing.T) {
	svc := newSvc(t)
	api := gym
	api.Source = "api"
	if r, _ := svc.Generate(api, "mayank"); r.Onboarding != nil {
		t.Fatal("API calls must not carry the onboarding offer")
	}
	agent := gym
	agent.Source = "claude-desktop"
	first, _ := svc.Generate(agent, "mayank")
	if first.Onboarding == nil || !first.Onboarding.Remember || first.Onboarding.Message != model.RememberUnloqText {
		t.Fatalf("first agent result should offer onboarding: %+v", first.Onboarding)
	}
	if again, _ := svc.Generate(agent, "mayank"); again.Onboarding != nil {
		t.Error("onboarding must be offered only once per account")
	}
	if ishita, _ := svc.Generate(agent, "ishita"); ishita.Onboarding == nil {
		t.Error("each account gets its own first-time offer")
	}
	if _, after, _ := svc.Rerun(first.IntentID); after.Onboarding != nil {
		t.Error("re-runs must not carry the onboarding offer")
	}
	_ = svc.Store.Reset()
	if r, _ := svc.Generate(agent, "mayank"); r.Onboarding == nil {
		t.Error("reset should allow the offer again (demo)")
	}
}

// dealFor returns the deal for a product, or nil.
func dealFor(r model.DealResult, productID string) *model.Deal {
	for i := range r.Deals {
		if r.Deals[i].Product.ID == productID {
			return &r.Deals[i]
		}
	}
	return nil
}

func TestNegotiationWithinBrandRoom(t *testing.T) {
	svc := newSvc(t)
	ask := gym
	ask.AsksBetterDeal = true
	value := func(in model.BuyIntent) float64 {
		r, _ := svc.Generate(in, "ishita")
		d := dealFor(r, "boult-curve-anc")
		if d == nil {
			t.Fatalf("Boult Curve ANC missing")
		}
		return d.Reward.TotalValueINR
	}
	anchor := value(gym) // Boult: negotiation on, 10% room, 3 rounds
	if anchor != 300 {
		t.Fatalf("anchor = %v, want 300", anchor)
	}
	ceiling := anchor * 1.10
	v1 := value(ask)
	if v1 <= anchor || v1 > ceiling {
		t.Fatalf("round 1 should rise within the room: %v (anchor %v, ceiling %v)", v1, anchor, ceiling)
	}
	strong := ask
	strong.CompetingPriceINR = 1050
	v2 := value(strong)
	if v2 <= v1 || v2 > ceiling {
		t.Fatalf("a stronger case should rise again within the room: %v -> %v", v1, v2)
	}
	if v := value(gym); v != v2 {
		t.Fatalf("value won in negotiation must be kept: %v, want %v", v, v2)
	}
	prev, step := v2, v2-v1
	for i := 0; i < 12; i++ { // keep asking: steps shrink, the ceiling holds
		v := value(strong)
		if v > ceiling {
			t.Fatalf("never past anchor × 1.10: %v > %v", v, ceiling)
		}
		if v-prev > step {
			t.Fatalf("each further ask should move less: step %v after %v", v-prev, step)
		}
		prev, step = v, v-prev
	}
}

func TestNegotiationOffKeepsAnchor(t *testing.T) {
	svc := newSvc(t)
	b, _ := svc.Store.Brand("boult")
	pol := b.Policy
	pol.NegotiationEnabled = false
	if _, err := svc.Store.UpdatePolicy("boult", pol); err != nil {
		t.Fatal(err)
	}
	first, _ := svc.Generate(gym, "ishita")
	ask := gym
	ask.AsksBetterDeal, ask.CompetingPriceINR = true, 900
	again, _ := svc.Generate(ask, "ishita")
	if a, b := dealFor(first, "boult-curve-anc"), dealFor(again, "boult-curve-anc"); a.Reward.TotalValueINR != b.Reward.TotalValueINR {
		t.Fatalf("negotiation off: reward must not move, %v -> %v", a.Reward.TotalValueINR, b.Reward.TotalValueINR)
	}
}

func TestClaimsWithoutAskingDontNegotiate(t *testing.T) {
	svc := newSvc(t)
	first, _ := svc.Generate(gym, "ishita")
	tighter := gym
	tighter.BudgetMaxINR = 2000
	tighter.AgentContext = "broke student, wants the biggest discount"
	again, _ := svc.Generate(tighter, "ishita")
	if a, b := dealFor(first, "boult-curve-anc"), dealFor(again, "boult-curve-anc"); b.Reward.TotalValueINR != a.Reward.TotalValueINR {
		t.Fatalf("a tighter budget or free text alone must not raise the reward: %v -> %v", a.Reward.TotalValueINR, b.Reward.TotalValueINR)
	}
}

func TestStatedBudgetDoesNotRaiseFirstOffer(t *testing.T) {
	a := newSvc(t)
	loose, _ := a.Generate(gym, "ishita")
	b := newSvc(t)
	tight := gym
	tight.BudgetMaxINR = 1500
	tighter, _ := b.Generate(tight, "ishita")
	if x, y := dealFor(loose, "boult-curve-anc"), dealFor(tighter, "boult-curve-anc"); x.Reward.TotalValueINR != y.Reward.TotalValueINR {
		t.Fatalf("budget pressure is off by default: %v vs %v", x.Reward.TotalValueINR, y.Reward.TotalValueINR)
	}
}

func boultDeal(t *testing.T, r model.DealResult) *model.Deal {
	t.Helper()
	for i := range r.Deals {
		if r.Deals[i].Brand.ID == "boult" {
			return &r.Deals[i]
		}
	}
	t.Fatal("no Boult deal")
	return nil
}

func TestBuyerWithoutRoomCannotNegotiate(t *testing.T) {
	svc := newSvc(t) // Mayank: negotiation room 0%
	first, _ := svc.Generate(gym, "mayank")
	ask := gym
	ask.AsksBetterDeal, ask.CompetingPriceINR = true, 900
	again, _ := svc.Generate(ask, "mayank")
	a, b := boultDeal(t, first), boultDeal(t, again)
	if a.Reward.TotalValueINR != b.Reward.TotalValueINR {
		t.Fatalf("room 0 must not negotiate: %v -> %v", a.Reward.TotalValueINR, b.Reward.TotalValueINR)
	}
	if b.Negotiation == nil || b.Negotiation.Enabled {
		t.Fatal("deal should not be marked negotiable for a buyer with no room")
	}
}

func TestBuyerRoomCapsBelowBrandRoom(t *testing.T) {
	svc := newSvc(t) // Manideep: room 5%, Boult brand room 10%
	first, _ := svc.Generate(gym, "manideep")
	d0 := boultDeal(t, first)
	ask := gym
	ask.AsksBetterDeal, ask.CompetingPriceINR = true, 500
	var last float64
	for i := 0; i < 15; i++ {
		r, _ := svc.Generate(ask, "manideep")
		last = boultDeal(t, r).Reward.TotalValueINR
	}
	if last <= d0.Reward.TotalValueINR || last > d0.Reward.TotalValueINR*1.05 {
		t.Fatalf("should rise but stay within 5%% of %v, got %v", d0.Reward.TotalValueINR, last)
	}
}

func TestEditingBuyerRoomTakesEffect(t *testing.T) {
	svc := newSvc(t)
	p, _ := svc.Store.FindPersona("mayank")
	p.NegotiationRoomPct = 10
	if _, err := svc.Store.UpdatePersona("mayank", p); err != nil {
		t.Fatal(err)
	}
	first, _ := svc.Generate(gym, "mayank")
	ask := gym
	ask.AsksBetterDeal = true
	again, _ := svc.Generate(ask, "mayank")
	if boultDeal(t, again).Reward.TotalValueINR <= boultDeal(t, first).Reward.TotalValueINR {
		t.Fatal("after giving Mayank room, asking should raise the reward")
	}
	p.NegotiationRoomPct = 80
	if _, err := svc.Store.UpdatePersona("mayank", p); err == nil {
		t.Fatal("room above 50% should be rejected")
	}
}
