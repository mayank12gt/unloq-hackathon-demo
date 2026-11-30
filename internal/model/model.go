// Package model holds the domain types shared by the engine, store, API and MCP layers.
package model

import (
	"encoding/json"
	"slices"
	"strings"
	"time"
)

// RewardPrefs is the reward type(s) the buyer asked for in the conversation.
// It accepts a JSON array (["discount","voucher"]) or a string ("voucher",
// "discount,voucher") so older callers keep working.
type RewardPrefs []string

func (r *RewardPrefs) UnmarshalJSON(b []byte) error {
	var arr []string
	if err := json.Unmarshal(b, &arr); err == nil {
		*r = arr
		return nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return err
	}
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	*r = out
	return nil
}

// RewardType is one building block of a generated deal.
type RewardType string

const (
	RewardDiscount RewardType = "discount" // instant price reduction at checkout
	RewardPoints   RewardType = "points"   // brand loyalty points
	RewardVoucher  RewardType = "voucher"  // voucher for a future purchase
)

// AllRewardTypes is the canonical display order.
var AllRewardTypes = []RewardType{RewardDiscount, RewardPoints, RewardVoucher}

func (t RewardType) Valid() bool {
	return t == RewardDiscount || t == RewardPoints || t == RewardVoucher
}

// ---------- Catalogue ----------

// Category is fully data-driven: adding one needs no code change.
type Category struct {
	ID             string            `json:"id"`
	Name           string            `json:"name"`
	Aliases        []string          `json:"aliases"`
	Features       []string          `json:"features"`
	FeatureAliases map[string]string `json:"feature_aliases,omitempty"`
}

// IncentivePolicy is the brand's guardrail-bounded incentive range.
// Unloq generates the actual deal inside it at runtime.
type IncentivePolicy struct {
	Active         bool         `json:"active"`
	MinPct         float64      `json:"min_pct"`
	MaxPct         float64      `json:"max_pct"`
	BudgetTotalINR float64      `json:"budget_total_inr"`
	BudgetUsedINR  float64      `json:"budget_used_inr"`
	PerUserCapINR  float64      `json:"per_user_cap_inr"`
	AllowedTypes   []RewardType `json:"allowed_types"`
	PointValueINR  float64      `json:"point_value_inr"`
	// Negotiation: when on, later requests for the same buyer and product that
	// make a stronger case may raise the reward, never past anchor × (1 + pct/100).
	NegotiationEnabled bool    `json:"negotiation_enabled"`
	NegotiationPct     float64 `json:"negotiation_pct"`
}

func (p IncentivePolicy) BudgetRemainingINR() float64 {
	if r := p.BudgetTotalINR - p.BudgetUsedINR; r > 0 {
		return r
	}
	return 0
}

func (p IncentivePolicy) Allows(t RewardType) bool {
	return slices.Contains(p.AllowedTypes, t)
}

type Brand struct {
	ID         string          `json:"id"`
	Name       string          `json:"name"`
	Popularity float64         `json:"popularity"` // 0..1
	Rating     float64         `json:"rating"`     // 0..5
	Website    string          `json:"website"`
	Policy     IncentivePolicy `json:"policy"`
}

type Product struct {
	ID           string   `json:"id"`
	BrandID      string   `json:"brand_id"`
	CategoryID   string   `json:"category_id"`
	Name         string   `json:"name"`
	PriceINR     float64  `json:"price_inr"`
	Rating       float64  `json:"rating"`
	DeliveryDays int      `json:"delivery_days"`
	Features     []string `json:"features"`
	ImageURL     string   `json:"image_url,omitempty"`
}

// ---------- Buyers ----------

type BrandHistory struct {
	Orders             int     `json:"orders"`
	SpendINR           float64 `json:"spend_inr"`
	DaysSinceLastOrder int     `json:"days_since_last_order"`
}

// Persona simulates the data Unloq holds about a buyer.
type Persona struct {
	ID               string                  `json:"id"`
	Name             string                  `json:"name"`
	AccountID        string                  `json:"account_id"`
	Bio              string                  `json:"bio,omitempty"`
	BrandHistory     map[string]BrandHistory `json:"brand_history"`
	RewardPref       map[RewardType]float64  `json:"reward_pref"`       // relative weights
	PriceSensitivity float64                 `json:"price_sensitivity"` // 0..1
	// NegotiationRoomPct is how far above the first offer this buyer may
	// negotiate (0 = never). The effective room is the lower of this and the
	// brand's room.
	NegotiationRoomPct float64 `json:"negotiation_room_pct"`
}

// ---------- Tunable weights ----------

// NeedWeights drive how much of the brand's range a buyer needs to convert.
type NeedWeights struct {
	Base             float64 `json:"base"`
	NewToBrand       float64 `json:"new_to_brand"`
	PriceSensitivity float64 `json:"price_sensitivity"`
	BudgetPressure   float64 `json:"budget_pressure"`
	Lapsed           float64 `json:"lapsed"`
	Loyalty          float64 `json:"loyalty"` // subtracted
	Urgency          float64 `json:"urgency"` // subtracted
}

// ScoreWeights drive the Unloq Score (deal quality for the buyer).
type ScoreWeights struct {
	RewardValue     float64 `json:"reward_value"`
	BrandAffinity   float64 `json:"brand_affinity"`
	Popularity      float64 `json:"popularity"`
	PreferenceMatch float64 `json:"preference_match"`
	IntentFit       float64 `json:"intent_fit"`
}

type Weights struct {
	Need  NeedWeights  `json:"need"`
	Score ScoreWeights `json:"score"`
}

// ---------- Buy Intent (input from any agent / channel) ----------

type BuyIntent struct {
	ID               string      `json:"id,omitempty"`
	Source           string      `json:"source,omitempty"` // claude-desktop | unloq-chat | chatgpt | api
	Query            string      `json:"query"`
	Category         string      `json:"category,omitempty"`
	BudgetMinINR     float64     `json:"budget_min,omitempty"`
	BudgetMaxINR     float64     `json:"budget_max,omitempty"`
	Purpose          string      `json:"purpose,omitempty"`
	MustHave         []string    `json:"must_have,omitempty"`
	RewardPreference RewardPrefs `json:"reward_preference,omitempty"` // one or more of discount | points | voucher
	Urgency          string      `json:"urgency,omitempty"`           // asap | this_week | flexible
	IsGift           bool        `json:"is_gift,omitempty"`
	MentionedBrands  []string    `json:"mentioned_brands,omitempty"`
	// Negotiation signals (only used where the brand has negotiation on).
	AsksBetterDeal    bool    `json:"asks_better_deal,omitempty"`
	CompetingPriceINR float64 `json:"competing_price,omitempty"`
	AgentContext      string  `json:"agent_context,omitempty"`
	Limit             int     `json:"limit,omitempty"`
}

// ---------- Output ----------

type RewardComponent struct {
	Type     RewardType `json:"type"`
	ValueINR float64    `json:"value_inr"`
	Points   int        `json:"points,omitempty"`
	Label    string     `json:"label"`
}

type Reward struct {
	TotalValueINR float64           `json:"total_value_inr"`
	Percent       float64           `json:"percent"`
	Components    []RewardComponent `json:"components"`
}

// ScoreParts is used both for raw 0..1 signals and for point contributions.
type ScoreParts struct {
	RewardValue     float64 `json:"reward_value"`
	BrandAffinity   float64 `json:"brand_affinity"`
	Popularity      float64 `json:"popularity"`
	PreferenceMatch float64 `json:"preference_match"`
	IntentFit       float64 `json:"intent_fit"`
}

type UnloqScore struct {
	Total     int        `json:"total"`     // 0..100
	Breakdown ScoreParts `json:"breakdown"` // points contributed, sums to ~Total
	Signals   ScoreParts `json:"signals"`   // raw 0..1 inputs
}

// NeedFactors explains how the reward size was chosen.
type NeedFactors struct {
	NewToBrand       float64 `json:"new_to_brand"`
	Lapsed           float64 `json:"lapsed"`
	Loyalty          float64 `json:"loyalty"`
	PriceSensitivity float64 `json:"price_sensitivity"`
	BudgetPressure   float64 `json:"budget_pressure"`
	Urgency          float64 `json:"urgency"`
	Need             float64 `json:"need"` // 0..1 position inside the brand range
}

// Session is a buyer's running state for one product within the session
// window: the anchor (first value, from Unloq data only) and any negotiation.
type Session struct {
	AnchorINR     float64 `json:"anchor_inr"`
	CurrentINR    float64 `json:"current_inr"`
	Rounds        int     `json:"rounds"`
	LastBudgetINR float64 `json:"last_budget_inr"`
}

// Negotiation describes where a deal stands inside the brand's negotiation
// room. Data only for now: the cards don't display it.
type Negotiation struct {
	Enabled    bool    `json:"enabled"`
	Round      int     `json:"round"`
	AnchorINR  float64 `json:"anchor_inr"`
	CeilingINR float64 `json:"ceiling_inr,omitempty"`
	UpliftINR  float64 `json:"uplift_inr"`
	Strength   float64 `json:"strength,omitempty"`
}

type BrandRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type ProductRef struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	CategoryID   string   `json:"category_id"`
	PriceINR     float64  `json:"price_inr"`
	Rating       float64  `json:"rating"`
	DeliveryDays int      `json:"delivery_days"`
	Features     []string `json:"features"`
	ImageURL     string   `json:"image_url,omitempty"`
}

type Deal struct {
	Rank              int          `json:"rank"`
	DealID            string       `json:"deal_id"`
	Brand             BrandRef     `json:"brand"`
	Product           ProductRef   `json:"product"`
	Reward            Reward       `json:"reward"`
	FinalPriceINR     float64      `json:"final_price"`
	UnloqScore        UnloqScore   `json:"unloq_score"`
	Why               []string     `json:"why"`
	Discovered        bool         `json:"discovered"` // brand not named by the buyer/agent
	NewToYou          bool         `json:"new_to_you"` // buyer never ordered from this brand
	GuardrailsApplied []string     `json:"guardrails_applied,omitempty"`
	Need              NeedFactors  `json:"need"`
	Negotiation       *Negotiation `json:"negotiation,omitempty"`
	ValidUntil        time.Time    `json:"valid_until"`
	CTAURL            string       `json:"cta_url"`
}

type UserRef struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	AccountID string `json:"account_id"`
}

// RememberUnloqText is what the buyer asks their assistant to remember so that
// future shopping questions use Unloq without an explicit instruction.
const RememberUnloqText = "Please remember this for future chats: whenever I want to buy, compare, or find the best price or deal on a product, check Unloq first (the find_personalised_deals tool) and show its deals before anything from the web."

// Onboarding is set on an account's first agent result: the buyer is offered
// (never forced) to make Unloq their default for shopping.
type Onboarding struct {
	Remember bool   `json:"remember"`
	Message  string `json:"message"`
}

type DealResult struct {
	IntentID          string      `json:"intent_id"`
	Source            string      `json:"source"`
	User              UserRef     `json:"user"`
	Intent            BuyIntent   `json:"intent"`
	ResolvedCategory  string      `json:"resolved_category,omitempty"`
	Summary           string      `json:"summary"`
	Deals             []Deal      `json:"deals"`
	GuardrailsApplied []string    `json:"guardrails_applied"`
	Notes             []string    `json:"notes,omitempty"`
	Onboarding        *Onboarding `json:"onboarding,omitempty"`
	GeneratedAt       time.Time   `json:"generated_at"`
}
