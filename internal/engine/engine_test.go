package engine

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"unloq/data"
	"unloq/internal/model"
)

type fixture struct {
	seed   data.Seed
	brands map[string]model.Brand
}

func load(t *testing.T) fixture {
	t.Helper()
	seed, err := data.Parse(data.SeedJSON)
	if err != nil {
		t.Fatal(err)
	}
	b := map[string]model.Brand{}
	for _, br := range seed.Brands {
		b[br.ID] = br
	}
	return fixture{seed, b}
}

func (f fixture) persona(t *testing.T, id string) model.Persona {
	for _, p := range f.seed.Personas {
		if p.ID == id {
			return p
		}
	}
	t.Fatalf("no persona %s", id)
	return model.Persona{}
}

func (f fixture) input(p model.Persona) Input {
	return Input{Categories: f.seed.Categories, Brands: f.brands, Products: f.seed.Products, Persona: p, Weights: f.seed.Weights, Now: time.Unix(0, 0)}
}

var gym = model.BuyIntent{ID: "bi_test", Query: "best headphones under 5k for the gym", Category: "headphones", BudgetMaxINR: 5000, MustHave: []string{"sweatproof", "mic"}}

func dealFor(r model.DealResult, brandID string) *model.Deal {
	for i := range r.Deals {
		if r.Deals[i].Brand.ID == brandID {
			return &r.Deals[i]
		}
	}
	return nil
}

func TestSamePromptDifferentBuyers(t *testing.T) {
	f := load(t)
	want := map[string]string{"mayank": "hammer", "ishita": "boult", "manideep": "sony"}
	for pid, brand := range want {
		r := Generate(f.input(f.persona(t, pid)), gym)
		if len(r.Deals) != 5 {
			t.Fatalf("%s: want 5 deals, got %d", pid, len(r.Deals))
		}
		if got := r.Deals[0].Brand.ID; got != brand {
			t.Errorf("%s: top brand = %s, want %s", pid, got, brand)
		}
	}
}

func TestLoyalBuyerSmallerRewardHigherScore(t *testing.T) {
	f := load(t)
	r := Generate(f.input(f.persona(t, "mayank")), gym)
	hammer, sony := dealFor(r, "hammer"), dealFor(r, "sony")
	if hammer == nil || sony == nil {
		t.Fatal("expected hammer and sony deals")
	}
	if hammer.Reward.Percent >= sony.Reward.Percent {
		t.Errorf("loyal brand reward %.1f%% should be below new-brand %.1f%%", hammer.Reward.Percent, sony.Reward.Percent)
	}
	if hammer.UnloqScore.Total <= sony.UnloqScore.Total {
		t.Errorf("loyal brand score %d should beat %d", hammer.UnloqScore.Total, sony.UnloqScore.Total)
	}
	if hammer.NewToYou || !sony.NewToYou {
		t.Error("new_to_you flags wrong")
	}
}

func TestStatedPreferenceOverridesStored(t *testing.T) {
	f := load(t)
	in := gym
	in.RewardPreference = model.RewardPrefs{"voucher"}
	d := dealFor(Generate(f.input(f.persona(t, "mayank")), in), "hammer")
	if d == nil || dominant(d.Reward) != model.RewardVoucher {
		t.Fatalf("want voucher-dominant hammer deal, got %+v", d)
	}
}

func TestPersonaPreferenceShapesReward(t *testing.T) {
	f := load(t)
	p := f.persona(t, "mayank")
	before := dealFor(Generate(f.input(p), gym), "hammer")
	p.RewardPref = map[model.RewardType]float64{model.RewardVoucher: 0.8, model.RewardDiscount: 0.1, model.RewardPoints: 0.1}
	after := dealFor(Generate(f.input(p), gym), "hammer")
	if dominant(before.Reward) != model.RewardPoints || dominant(after.Reward) != model.RewardVoucher {
		t.Errorf("dominant reward before=%s after=%s", dominant(before.Reward), dominant(after.Reward))
	}
	if math.Abs(before.Reward.TotalValueINR-after.Reward.TotalValueINR) > 10 {
		t.Errorf("preference must change shape, not cost: %v vs %v", before.Reward.TotalValueINR, after.Reward.TotalValueINR)
	}
}

func TestGiftIntentChangesTopPick(t *testing.T) {
	f := load(t)
	in := model.BuyIntent{ID: "bi_gift", Query: "headphones under 5k, gift for my brother by friday", Category: "headphones", BudgetMaxINR: 5000, IsGift: true, Urgency: "this_week"}
	r := Generate(f.input(f.persona(t, "mayank")), in)
	if r.Deals[0].Brand.ID == "hammer" {
		t.Error("gift intent should not be driven by the buyer's own brand loyalty")
	}
}

func TestSessionCeilingCapsReward(t *testing.T) {
	f := load(t)
	ishita := f.persona(t, "ishita")
	var prod model.Product
	for _, p := range f.seed.Products {
		if p.ID == "boult-curve-anc" {
			prod = p
		}
	}
	c := candidate{product: prod, brand: f.brands["boult"], featureRatio: 1}
	pref := effectivePreference(ishita, nil, nil)
	in := f.input(ishita)
	free, _ := buildDeal(in, gym, c, pref)
	in.Sessions = map[string]model.Session{prod.ID: {AnchorINR: 100, CurrentINR: 100}}
	capped, _ := buildDeal(in, gym, c, pref)
	if free.Reward.TotalValueINR <= 100 {
		t.Fatalf("test needs an uncapped reward above 100, got %v", free.Reward.TotalValueINR)
	}
	if capped.Reward.TotalValueINR > 100 {
		t.Errorf("ceiling breached: %v", capped.Reward.TotalValueINR)
	}
	found := false
	for _, g := range capped.GuardrailsApplied {
		found = found || g == GuardSessionCeil
	}
	if !found {
		t.Error("session_ceiling guard not reported")
	}
}

func TestOverBudgetProductNeedsDiscountToFit(t *testing.T) {
	f := load(t)
	var jbl model.Product
	for _, p := range f.seed.Products {
		if p.ID == "jbl-endurance-peak-3" {
			jbl = p
		}
	}
	c := candidate{product: jbl, brand: f.brands["jbl"], featureRatio: 1}
	ishita := f.persona(t, "ishita")
	pref := effectivePreference(ishita, nil, nil)
	d, ok := buildDeal(f.input(ishita), gym, c, pref)
	if !ok || d.FinalPriceINR > gym.BudgetMaxINR {
		t.Fatalf("expected fitted deal under budget, ok=%v final=%v", ok, d.FinalPriceINR)
	}
	noDiscount := f.brands["jbl"]
	noDiscount.Policy.AllowedTypes = []model.RewardType{model.RewardVoucher}
	c.brand = noDiscount
	if _, ok := buildDeal(f.input(ishita), gym, c, pref); ok {
		t.Error("over-budget product without discount must be dropped")
	}
}

func TestPolicyChangeChangesDeal(t *testing.T) {
	f := load(t)
	p := f.persona(t, "mayank")
	before := dealFor(Generate(f.input(p), gym), "hammer")
	h := f.brands["hammer"]
	h.Policy.MinPct = 12
	f.brands["hammer"] = h
	after := dealFor(Generate(f.input(p), gym), "hammer")
	if after.Reward.TotalValueINR <= before.Reward.TotalValueINR {
		t.Errorf("raising min_pct should raise reward: %v -> %v", before.Reward.TotalValueINR, after.Reward.TotalValueINR)
	}
}

func TestScoreWeightsChangeRanking(t *testing.T) {
	f := load(t)
	in := f.input(f.persona(t, "mayank"))
	in.Weights.Score.BrandAffinity = 0
	if r := Generate(in, gym); r.Deals[0].Brand.ID == "hammer" {
		t.Error("with brand affinity weighted to 0, loyalty should no longer win")
	}
}

func TestGuardrailsAndScoreInvariants(t *testing.T) {
	f := load(t)
	for _, p := range f.seed.Personas {
		for _, it := range []model.BuyIntent{gym, {ID: "x", Query: "smartwatch", BudgetMaxINR: 8000}, {ID: "y", Query: "running shoes under 5000", BudgetMaxINR: 5000}} {
			for _, d := range Generate(f.input(p), it).Deals {
				pol := f.brands[d.Brand.ID].Policy
				if d.Reward.TotalValueINR > pol.PerUserCapINR+0.01 {
					t.Errorf("%s %s: reward %v over cap %v", p.ID, d.Product.ID, d.Reward.TotalValueINR, pol.PerUserCapINR)
				}
				if d.Reward.Percent > pol.MaxPct+0.01 {
					t.Errorf("%s %s: %v%% over max %v%%", p.ID, d.Product.ID, d.Reward.Percent, pol.MaxPct)
				}
				for _, c := range d.Reward.Components {
					if !pol.Allows(c.Type) {
						t.Errorf("%s: %s not allowed for %s", d.Product.ID, c.Type, d.Brand.ID)
					}
				}
				b := d.UnloqScore.Breakdown
				sum := b.RewardValue + b.BrandAffinity + b.Popularity + b.PreferenceMatch + b.IntentFit
				if math.Abs(sum-float64(d.UnloqScore.Total)) > 1 {
					t.Errorf("breakdown %v != total %d", sum, d.UnloqScore.Total)
				}
			}
		}
	}
}

func TestResolveCategory(t *testing.T) {
	f := load(t)
	cases := []struct {
		in   model.BuyIntent
		want string
	}{
		{model.BuyIntent{Category: "earbuds"}, "headphones"},
		{model.BuyIntent{Category: "Smart Watch"}, "smartwatches"},
		{model.BuyIntent{Query: "need a powerbank for travel"}, "power_banks"},
		{model.BuyIntent{Query: "comfortable running shoes"}, "running_shoes"},
		{model.BuyIntent{Category: "speakers"}, "speakers"},
	}
	for _, tc := range cases {
		c := ResolveCategory(f.seed.Categories, tc.in)
		if c == nil || c.ID != tc.want {
			t.Errorf("%+v -> %v, want %s", tc.in, c, tc.want)
		}
	}
	if c := ResolveCategory(f.seed.Categories, model.BuyIntent{Query: "gaming laptop"}); c != nil {
		t.Errorf("laptop should not resolve, got %s", c.ID)
	}
}

func TestFeatureAliases(t *testing.T) {
	f := load(t)
	got := NormalizeFeatures(&f.seed.Categories[0], []string{"Noise Cancellation", "waterproof", "mic"})
	want := []string{"anc", "sweatproof", "mic"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestINRFormatting(t *testing.T) {
	for in, want := range map[float64]string{999: "999", 4999: "4,999", 123456: "1,23,456", 1234567: "12,34,567"} {
		if got := inr(in); got != want {
			t.Errorf("inr(%v)=%s want %s", in, got, want)
		}
	}
}

func TestStatedMixSplitsReward(t *testing.T) {
	f := load(t)
	in := gym
	in.RewardPreference = model.RewardPrefs{"discount", "voucher"}
	for _, d := range Generate(f.input(f.persona(t, "ishita")), in).Deals {
		pol := f.brands[d.Brand.ID].Policy
		if !pol.Allows(model.RewardDiscount) || !pol.Allows(model.RewardVoucher) {
			continue
		}
		types := map[model.RewardType]bool{}
		for _, c := range d.Reward.Components {
			types[c.Type] = true
		}
		if !types[model.RewardDiscount] || !types[model.RewardVoucher] {
			t.Errorf("%s: asked for discount + voucher, got %+v", d.Product.Name, d.Reward.Components)
		}
		if len(d.Why) < 2 || !strings.Contains(strings.Join(d.Why, " "), "Split between") {
			t.Errorf("%s: why should mention the split: %v", d.Product.Name, d.Why)
		}
	}
}

func TestRewardPrefsAcceptsStringOrArray(t *testing.T) {
	var a, b, c model.BuyIntent
	_ = json.Unmarshal([]byte(`{"reward_preference":"voucher"}`), &a)
	_ = json.Unmarshal([]byte(`{"reward_preference":["discount","voucher"]}`), &b)
	_ = json.Unmarshal([]byte(`{"reward_preference":"discount, voucher"}`), &c)
	if len(a.RewardPreference) != 1 || len(b.RewardPreference) != 2 || len(c.RewardPreference) != 2 {
		t.Fatalf("got %v %v %v", a.RewardPreference, b.RewardPreference, c.RewardPreference)
	}
}
