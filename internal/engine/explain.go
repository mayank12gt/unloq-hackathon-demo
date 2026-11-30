package engine

import (
	"fmt"
	"slices"
	"strings"

	"unloq/internal/model"
)

const maxReasons = 4

// explain produces short, buyer-facing reasons. Agents tend to reuse these
// verbatim, so they are written as finished sentences.
func explain(p model.Persona, intent model.BuyIntent, d model.Deal, f buyerFacts, userPref map[model.RewardType]float64) []string {
	var why []string
	brand := d.Brand.Name

	switch {
	case intent.IsGift:
		why = append(why, fmt.Sprintf("Popular, %.1f★-rated pick: a safe choice for a gift", d.Product.Rating))
	case f.loyalty > 0:
		why = append(why, fmt.Sprintf("You've ordered from %s %d× (last %d days ago), so this deal is built around that", brand, f.history.Orders, f.history.DaysSinceLastOrder))
	case f.lapsed > 0:
		why = append(why, fmt.Sprintf("Welcome-back offer: %d days since your last %s order", f.history.DaysSinceLastOrder, brand))
	case f.newTo > 0 && d.Need.Need >= 0.5:
		why = append(why, fmt.Sprintf("New to %s for you, so it comes with a bigger first-order reward", brand))
	case f.newTo > 0:
		why = append(why, "A new brand for you, picked to fit what you asked for")
	}

	// Reward shape vs preference.
	dom := dominant(d.Reward)
	top := topPref(userPref)
	if stated := NormalizeRewardPreferences(intent.RewardPreference); len(stated) > 0 {
		var got []string
		for _, c := range d.Reward.Components {
			if slices.Contains(stated, c.Type) {
				got = append(got, rewardNoun(c.Type))
			}
		}
		switch {
		case len(stated) > 1 && len(got) > 1:
			why = append(why, fmt.Sprintf("Split between %s, as you asked", strings.Join(got, " and ")))
		case len(got) > 0 && slices.Contains(stated, dom):
			why = append(why, fmt.Sprintf("Reward mostly as %s, as you asked", rewardNoun(dom)))
		default:
			var want []string
			for _, t := range stated {
				want = append(want, rewardNoun(t))
			}
			why = append(why, fmt.Sprintf("%s doesn't offer %s, so you get %s instead", brand, strings.Join(want, " or "), rewardNoun(dom)))
		}
	} else if dom != "" && dom == top {
		why = append(why, fmt.Sprintf("Reward mostly as %s, which you usually prefer", rewardNoun(dom)))
	}

	if intent.BudgetMaxINR > 0 && d.Product.PriceINR > intent.BudgetMaxINR && d.FinalPriceINR <= intent.BudgetMaxINR {
		why = append(why, fmt.Sprintf("Instant discount brings it under your ₹%s budget", inr(intent.BudgetMaxINR)))
	}

	if len(intent.MustHave) > 0 {
		var matched []string
		have := map[string]bool{}
		for _, f := range d.Product.Features {
			have[f] = true
		}
		for _, f := range intent.MustHave {
			if have[f] {
				matched = append(matched, strings.ReplaceAll(f, "_", " "))
			}
		}
		if len(matched) == len(intent.MustHave) {
			why = append(why, fmt.Sprintf("Has everything you asked for: %s", strings.Join(matched, ", ")))
		} else if len(matched) > 0 {
			why = append(why, fmt.Sprintf("Matches %d of %d must-haves (%s)", len(matched), len(intent.MustHave), strings.Join(matched, ", ")))
		}
	}

	if urgencyLevel(intent.Urgency) > 0 {
		why = append(why, fmt.Sprintf("Delivers in %d days", d.Product.DeliveryDays))
	}

	if len(why) > maxReasons {
		why = why[:maxReasons]
	}
	return why
}

func dominant(r model.Reward) model.RewardType {
	var best model.RewardType
	bestV := 0.0
	for _, c := range r.Components {
		if c.ValueINR > bestV {
			best, bestV = c.Type, c.ValueINR
		}
	}
	return best
}

func topPref(pref map[model.RewardType]float64) model.RewardType {
	var best model.RewardType
	bestV := -1.0
	for _, t := range model.AllRewardTypes {
		if v, ok := pref[t]; ok && v > bestV {
			best, bestV = t, v
		}
	}
	return best
}

func rewardNoun(t model.RewardType) string {
	switch t {
	case model.RewardDiscount:
		return "an instant discount"
	case model.RewardPoints:
		return "points"
	case model.RewardVoucher:
		return "a voucher"
	}
	return string(t)
}

func summarize(res model.DealResult) string {
	if len(res.Deals) == 0 {
		return fmt.Sprintf("No Unloq deals matched for %s right now.", res.User.Name)
	}
	top := res.Deals[0]
	parts := []string{}
	for _, c := range top.Reward.Components {
		if c.Type == model.RewardDiscount {
			continue
		}
		parts = append(parts, c.Label)
	}
	extra := ""
	if len(parts) > 0 {
		extra = " + " + strings.Join(parts, " + ")
	}
	return fmt.Sprintf("%d personalised Unloq deal(s) for %s. Top pick: %s at ₹%s%s (Unloq Score %d/100).",
		len(res.Deals), res.User.Name, top.Product.Name, inr(top.FinalPriceINR), extra, top.UnloqScore.Total)
}
