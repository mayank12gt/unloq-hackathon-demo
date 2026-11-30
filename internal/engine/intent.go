package engine

import (
	"slices"
	"strings"

	"unloq/internal/model"
)

func norm(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	return strings.Join(strings.Fields(s), " ")
}

func normFeature(s string) string {
	s = norm(s)
	s = strings.ReplaceAll(s, "-", "_")
	return strings.ReplaceAll(s, " ", "_")
}

// ResolveCategory maps the agent's category (or, failing that, the free-text
// query) onto a catalogue category using ids, names and aliases.
func ResolveCategory(cats []model.Category, intent model.BuyIntent) *model.Category {
	match := func(term string) *model.Category {
		t := norm(term)
		if t == "" {
			return nil
		}
		for i := range cats {
			c := &cats[i]
			if t == norm(c.ID) || t == norm(c.Name) || normFeature(t) == c.ID {
				return c
			}
			for _, a := range c.Aliases {
				if t == norm(a) {
					return c
				}
			}
		}
		return nil
	}
	if c := match(intent.Category); c != nil {
		return c
	}
	if c := match(strings.TrimSuffix(norm(intent.Category), "s")); c != nil {
		return c
	}
	// Fall back to scanning the query for the longest alias/name mention.
	q := " " + norm(intent.Query+" "+intent.Category) + " "
	var best *model.Category
	bestLen := 0
	for i := range cats {
		c := &cats[i]
		terms := append([]string{c.Name, strings.ReplaceAll(c.ID, "_", " ")}, c.Aliases...)
		for _, a := range terms {
			a = norm(a)
			if a != "" && strings.Contains(q, " "+a+" ") && len(a) > bestLen {
				best, bestLen = c, len(a)
			}
		}
	}
	return best
}

// NormalizeFeatures maps free-text feature asks onto the category vocabulary.
// Unknown features are kept (they lower the intent-fit score) so nothing the
// buyer asked for is silently dropped.
func NormalizeFeatures(c *model.Category, asks []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range asks {
		f := normFeature(a)
		if f == "" {
			continue
		}
		if c != nil {
			if mapped, ok := c.FeatureAliases[norm(a)]; ok {
				f = mapped
			} else if mapped, ok := c.FeatureAliases[f]; ok {
				f = mapped
			}
		}
		if !seen[f] {
			seen[f] = true
			out = append(out, f)
		}
	}
	return out
}

// NormalizeRewardPreferences maps the stated preferences onto reward types,
// dropping unknown values and duplicates, in the order given.
func NormalizeRewardPreferences(prefs []string) []model.RewardType {
	var out []model.RewardType
	for _, p := range prefs {
		if t := NormalizeRewardPreference(p); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func toStrings(ts []model.RewardType) []string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = string(t)
	}
	return out
}

// NormalizeRewardPreference returns a valid reward type or "".
func NormalizeRewardPreference(s string) model.RewardType {
	switch norm(s) {
	case "discount", "instant discount", "cashback", "price off", "money off":
		return model.RewardDiscount
	case "points", "point", "loyalty points", "reward points", "credit card points":
		return model.RewardPoints
	case "voucher", "vouchers", "gift card", "coupon":
		return model.RewardVoucher
	}
	return ""
}

func urgencyLevel(u string) float64 {
	switch norm(u) {
	case "asap", "today", "tomorrow", "urgent":
		return 1
	case "this_week", "this week", "by friday", "soon":
		return 0.5
	}
	return 0
}

func maxDeliveryDays(u string) int {
	switch urgencyLevel(u) {
	case 1:
		return 2
	case 0.5:
		return 5
	}
	return 0 // no limit
}

// mentionedBrand reports whether the buyer/agent already named this brand.
func mentionedBrand(intent model.BuyIntent, b model.Brand) bool {
	for _, m := range intent.MentionedBrands {
		if norm(m) == norm(b.Name) || norm(m) == b.ID {
			return true
		}
	}
	q := " " + norm(intent.Query) + " "
	return strings.Contains(q, " "+norm(b.Name)+" ")
}
