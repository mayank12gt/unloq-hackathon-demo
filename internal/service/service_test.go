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
