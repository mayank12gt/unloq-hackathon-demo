// Package service is the single entry point every channel (REST, MCP, chat)
// uses to turn a Buy Intent into personalised deals.
package service

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"unloq/internal/engine"
	"unloq/internal/model"
	"unloq/internal/store"
)

type DealService struct {
	Store *store.Store
	Now   func() time.Time
}

func New(s *store.Store) *DealService {
	return &DealService{Store: s, Now: time.Now}
}

// Generate resolves the buyer, runs the engine, applies session locks and
// records the intent in the live feed.
//
// identity is what the channel knows about the buyer (e.g. the Unloq account
// id configured in the Claude extension). The demo override wins over it.
func (svc *DealService) Generate(intent model.BuyIntent, identity string) (model.DealResult, error) {
	intent.Query = strings.TrimSpace(intent.Query)
	if intent.Query == "" && strings.TrimSpace(intent.Category) == "" {
		return model.DealResult{}, fmt.Errorf("%w: query or category is required", store.ErrInvalid)
	}
	if intent.BudgetMaxINR < 0 || intent.BudgetMinINR < 0 {
		return model.DealResult{}, fmt.Errorf("%w: budgets must be >= 0", store.ErrInvalid)
	}
	if intent.Source == "" {
		intent.Source = "api"
	}
	persona, _, err := svc.Store.ResolveBuyer(identity)
	if err != nil {
		return model.DealResult{}, fmt.Errorf("resolve buyer: %w", err)
	}
	return svc.run(intent, persona, "")
}

// Rerun re-evaluates a previous intent for the same buyer with the current
// policies, weights and persona data. Returns the original and the new result.
func (svc *DealService) Rerun(intentID string) (before, after model.DealResult, err error) {
	prev, err := svc.Store.FeedEntry(intentID)
	if err != nil {
		return before, after, err
	}
	persona, err := svc.Store.FindPersona(prev.PersonaID)
	if err != nil {
		return before, after, err
	}
	intent := prev.Intent
	intent.ID = ""
	after, err = svc.run(intent, persona, prev.ID)
	return prev.Result, after, err
}

func (svc *DealService) run(intent model.BuyIntent, persona model.Persona, rerunOf string) (model.DealResult, error) {
	now := svc.Now()
	intent.ID = newID("bi_")
	cats, brands, prods, weights := svc.Store.Snapshot()
	res := engine.Generate(engine.Input{
		Categories: cats,
		Brands:     brands,
		Products:   prods,
		Persona:    persona,
		Weights:    weights,
		Sessions:   svc.Store.Sessions(persona.ID, now),
		Now:        now,
	}, intent)
	if rerunOf == "" && len(res.Deals) > 0 && isAgentChannel(intent.Source) && svc.Store.FirstNudge(persona.ID) {
		res.Onboarding = &model.Onboarding{Remember: true, Message: model.RememberUnloqText}
	}
	svc.Store.RecordSessions(persona.ID, res.Intent, res.Deals, now)
	svc.Store.AddFeed(store.FeedEntry{
		ID: intent.ID, RerunOf: rerunOf, Source: intent.Source, PersonaID: persona.ID,
		Intent: intent, Result: res, CreatedAt: now,
	})
	return res, nil
}

// isAgentChannel is true for requests from an AI agent (not the API or CLI).
func isAgentChannel(source string) bool {
	switch strings.ToLower(source) {
	case "", "api", "cli", "postman", "console":
		return false
	}
	return true
}

func newID(prefix string) string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}
