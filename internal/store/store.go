// Package store is the in-memory, resettable state for the demo: catalogue,
// brand policies, personas, weights, session locks and the live intent feed.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"unloq/data"
	"unloq/internal/model"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid")
)

const (
	LockTTL     = 30 * time.Minute
	maxFeedSize = 200
)

// lock is a buyer's session state for one product (anchor, negotiation).
type lock struct {
	BrandID   string
	Session   model.Session
	ExpiresAt time.Time
}

// FeedEntry is one Buy Intent received from a channel plus what Unloq returned.
type FeedEntry struct {
	ID        string           `json:"id"` // == intent id
	RerunOf   string           `json:"rerun_of,omitempty"`
	Source    string           `json:"source"`
	PersonaID string           `json:"persona_id"`
	Intent    model.BuyIntent  `json:"intent"`
	Result    model.DealResult `json:"result"`
	CreatedAt time.Time        `json:"created_at"`
}

type Store struct {
	mu   sync.RWMutex
	seed []byte

	defaultPersona string
	categories     []model.Category
	brands         map[string]model.Brand
	brandOrder     []string
	products       []model.Product
	personas       map[string]model.Persona
	personaOrder   []string
	weights        model.Weights

	activePersona string          // demo override; "" = use real identity
	locks         map[string]lock // personaID|productID
	feed          []FeedEntry     // newest first
	nudged        map[string]bool // accounts already offered "remember Unloq"
}

// New loads the given seed JSON (use data.SeedJSON for the embedded default).
func New(seedJSON []byte) (*Store, error) {
	s := &Store{seed: seedJSON}
	if err := s.Reset(); err != nil {
		return nil, err
	}
	return s, nil
}

// Reset restores every piece of state to the seed.
func (s *Store) Reset() error {
	seed, err := data.Parse(s.seed)
	if err != nil {
		return fmt.Errorf("parse seed: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.defaultPersona = seed.DefaultPersona
	s.categories = seed.Categories
	s.weights = seed.Weights
	s.brands, s.brandOrder = map[string]model.Brand{}, nil
	for _, b := range seed.Brands {
		s.brands[b.ID] = b
		s.brandOrder = append(s.brandOrder, b.ID)
	}
	s.products = seed.Products
	s.personas, s.personaOrder = map[string]model.Persona{}, nil
	for _, p := range seed.Personas {
		if p.BrandHistory == nil {
			p.BrandHistory = map[string]model.BrandHistory{}
		}
		s.personas[p.ID] = p
		s.personaOrder = append(s.personaOrder, p.ID)
	}
	s.activePersona = ""
	s.locks = map[string]lock{}
	s.feed = nil
	s.nudged = map[string]bool{}
	return nil
}

// FirstNudge reports whether this buyer has not yet been offered to make Unloq
// their default for shopping, and records that they now have.
func (s *Store) FirstNudge(personaID string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.nudged[personaID] {
		return false
	}
	s.nudged[personaID] = true
	return true
}

// deepCopy keeps callers from mutating shared maps/slices.
func deepCopy[T any](v T) T {
	b, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(b, &out)
	return out
}

// ---------- Catalogue ----------

func (s *Store) Categories() []model.Category {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return deepCopy(s.categories)
}

func (s *Store) AddCategory(c model.Category) (model.Category, error) {
	c.ID = strings.TrimSpace(strings.ToLower(c.ID))
	if c.ID == "" || c.Name == "" {
		return c, fmt.Errorf("%w: id and name are required", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, ex := range s.categories {
		if ex.ID == c.ID {
			s.categories[i] = c // upsert
			return c, nil
		}
	}
	s.categories = append(s.categories, c)
	return c, nil
}

func (s *Store) Products(categoryID string) []model.Product {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var out []model.Product
	for _, p := range s.products {
		if categoryID == "" || p.CategoryID == categoryID {
			out = append(out, p)
		}
	}
	return deepCopy(out)
}

func (s *Store) AddProduct(p model.Product) (model.Product, error) {
	if p.ID == "" || p.Name == "" || p.PriceINR <= 0 {
		return p, fmt.Errorf("%w: id, name and price_inr are required", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.brands[p.BrandID]; !ok {
		return p, fmt.Errorf("%w: unknown brand_id %q", ErrInvalid, p.BrandID)
	}
	found := false
	for _, c := range s.categories {
		found = found || c.ID == p.CategoryID
	}
	if !found {
		return p, fmt.Errorf("%w: unknown category_id %q", ErrInvalid, p.CategoryID)
	}
	for i, ex := range s.products {
		if ex.ID == p.ID {
			s.products[i] = p
			return p, nil
		}
	}
	s.products = append(s.products, p)
	return p, nil
}

// ---------- Brands / policies ----------

func (s *Store) Brands() []model.Brand {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Brand, 0, len(s.brandOrder))
	for _, id := range s.brandOrder {
		out = append(out, s.brands[id])
	}
	return deepCopy(out)
}

func (s *Store) Brand(id string) (model.Brand, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.brands[id]
	if !ok {
		return b, ErrNotFound
	}
	return deepCopy(b), nil
}

// UpdatePolicy replaces a brand's incentive policy and clears that brand's
// session locks so the change shows up immediately.
func (s *Store) UpdatePolicy(brandID string, p model.IncentivePolicy) (model.Brand, error) {
	if p.MinPct < 0 || p.MaxPct < p.MinPct || p.MaxPct > 100 {
		return model.Brand{}, fmt.Errorf("%w: need 0 <= min_pct <= max_pct <= 100", ErrInvalid)
	}
	if p.NegotiationPct < 0 || p.NegotiationPct > 50 {
		return model.Brand{}, fmt.Errorf("%w: negotiation_pct must be 0..50", ErrInvalid)
	}
	for _, t := range p.AllowedTypes {
		if !t.Valid() {
			return model.Brand{}, fmt.Errorf("%w: unknown reward type %q", ErrInvalid, t)
		}
	}
	if len(p.AllowedTypes) == 0 {
		return model.Brand{}, fmt.Errorf("%w: at least one allowed reward type", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.brands[brandID]
	if !ok {
		return b, ErrNotFound
	}
	b.Policy = p
	s.brands[brandID] = b
	for k, l := range s.locks {
		if l.BrandID == brandID {
			delete(s.locks, k)
		}
	}
	return deepCopy(b), nil
}

// ---------- Weights ----------

func (s *Store) Weights() model.Weights {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.weights
}

func (s *Store) SetWeights(w model.Weights) model.Weights {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.weights = w
	s.locks = map[string]lock{}
	return w
}

// ---------- Personas ----------

func (s *Store) Personas() []model.Persona {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]model.Persona, 0, len(s.personaOrder))
	for _, id := range s.personaOrder {
		out = append(out, s.personas[id])
	}
	return deepCopy(out)
}

// FindPersona matches a persona id or Unloq account id (case-insensitive).
func (s *Store) FindPersona(idOrAccount string) (model.Persona, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.findLocked(idOrAccount)
}

func (s *Store) findLocked(idOrAccount string) (model.Persona, error) {
	k := strings.ToLower(strings.TrimSpace(idOrAccount))
	if p, ok := s.personas[k]; ok {
		return deepCopy(p), nil
	}
	for _, p := range s.personas {
		if strings.ToLower(p.AccountID) == k {
			return deepCopy(p), nil
		}
	}
	return model.Persona{}, ErrNotFound
}

// UpdatePersona replaces editable fields and clears the buyer's session locks.
func (s *Store) UpdatePersona(id string, p model.Persona) (model.Persona, error) {
	if p.PriceSensitivity < 0 || p.PriceSensitivity > 1 {
		return p, fmt.Errorf("%w: price_sensitivity must be 0..1", ErrInvalid)
	}
	if p.NegotiationRoomPct < 0 || p.NegotiationRoomPct > 50 {
		return p, fmt.Errorf("%w: negotiation_room_pct must be 0..50", ErrInvalid)
	}
	for t, w := range p.RewardPref {
		if !t.Valid() || w < 0 {
			return p, fmt.Errorf("%w: reward_pref keys must be discount|points|voucher with weights >= 0", ErrInvalid)
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.personas[id]
	if !ok {
		return p, ErrNotFound
	}
	for bid, h := range p.BrandHistory {
		if _, ok := s.brands[bid]; !ok {
			return p, fmt.Errorf("%w: unknown brand %q in brand_history", ErrInvalid, bid)
		}
		if h.Orders < 0 || h.DaysSinceLastOrder < 0 {
			return p, fmt.Errorf("%w: brand_history values must be >= 0", ErrInvalid)
		}
	}
	p.ID = cur.ID
	if p.Name == "" {
		p.Name = cur.Name
	}
	if p.AccountID == "" {
		p.AccountID = cur.AccountID
	}
	if p.BrandHistory == nil {
		p.BrandHistory = map[string]model.BrandHistory{}
	}
	s.personas[id] = p
	s.clearLocksLocked(id)
	return deepCopy(p), nil
}

// ---------- Demo identity override ----------

func (s *Store) ActivePersona() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.activePersona
}

// SetActivePersona sets the demo override; "" clears it (use real identity).
func (s *Store) SetActivePersona(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if id == "" {
		s.activePersona = ""
		return nil
	}
	p, err := s.findLocked(id)
	if err != nil {
		return err
	}
	s.activePersona = p.ID
	return nil
}

// ResolveBuyer applies the single identity rule:
// demo override → identity sent by the channel → default persona.
func (s *Store) ResolveBuyer(identity string) (model.Persona, string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.activePersona != "" {
		p, err := s.findLocked(s.activePersona)
		return p, "demo_override", err
	}
	if identity != "" {
		if p, err := s.findLocked(identity); err == nil {
			return p, "linked_account", nil
		}
	}
	p, err := s.findLocked(s.defaultPersona)
	return p, "default", err
}

// ---------- Session locks ----------

// Sessions returns this buyer's live session state per product.
func (s *Store) Sessions(personaID string, now time.Time) map[string]model.Session {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]model.Session{}
	prefix := personaID + "|"
	for k, l := range s.locks {
		if !strings.HasPrefix(k, prefix) {
			continue
		}
		if now.After(l.ExpiresAt) {
			delete(s.locks, k)
			continue
		}
		out[strings.TrimPrefix(k, prefix)] = l.Session
	}
	return out
}

// RecordSessions stores the first-issued value as the anchor for each
// buyer+product (so retries can't ratchet it up), and keeps any value won in
// negotiation plus the budget the buyer last stated.
func (s *Store) RecordSessions(personaID string, intent model.BuyIntent, deals []model.Deal, now time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range deals {
		k := personaID + "|" + d.Product.ID
		l, ok := s.locks[k]
		if !ok || now.After(l.ExpiresAt) {
			v := d.Reward.TotalValueINR
			s.locks[k] = lock{BrandID: d.Brand.ID, ExpiresAt: now.Add(LockTTL),
				Session: model.Session{AnchorINR: v, CurrentINR: v, LastBudgetINR: intent.BudgetMaxINR}}
			continue
		}
		if n := d.Negotiation; n != nil && n.Round > l.Session.Rounds {
			l.Session.Rounds = n.Round
			l.Session.CurrentINR = d.Reward.TotalValueINR
		}
		if intent.BudgetMaxINR > 0 {
			l.Session.LastBudgetINR = intent.BudgetMaxINR
		}
		s.locks[k] = l
	}
}

func (s *Store) clearLocksLocked(personaID string) {
	prefix := personaID + "|"
	for k := range s.locks {
		if strings.HasPrefix(k, prefix) {
			delete(s.locks, k)
		}
	}
}

// ---------- Feed ----------

func (s *Store) AddFeed(e FeedEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.feed = append([]FeedEntry{e}, s.feed...)
	if len(s.feed) > maxFeedSize {
		s.feed = s.feed[:maxFeedSize]
	}
}

func (s *Store) Feed(limit int) []FeedEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if limit <= 0 || limit > len(s.feed) {
		limit = len(s.feed)
	}
	return deepCopy(s.feed[:limit])
}

func (s *Store) FeedEntry(id string) (FeedEntry, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.feed {
		if e.ID == id {
			return deepCopy(e), nil
		}
	}
	return FeedEntry{}, ErrNotFound
}

// ---------- Engine snapshot ----------

// Snapshot returns consistent copies of everything the engine needs.
func (s *Store) Snapshot() ([]model.Category, map[string]model.Brand, []model.Product, model.Weights) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cats := deepCopy(s.categories)
	brands := deepCopy(s.brands)
	prods := deepCopy(s.products)
	sort.SliceStable(prods, func(i, j int) bool { return prods[i].ID < prods[j].ID })
	return cats, brands, prods, s.weights
}
