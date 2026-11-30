// Package data embeds the demo seed so the binary runs with no external files.
package data

import (
	_ "embed"
	"encoding/json"

	"unloq/internal/model"
)

//go:embed seed.json
var SeedJSON []byte

type Seed struct {
	DefaultPersona string           `json:"default_persona"`
	Weights        model.Weights    `json:"weights"`
	Categories     []model.Category `json:"categories"`
	Brands         []model.Brand    `json:"brands"`
	Products       []model.Product  `json:"products"`
	Personas       []model.Persona  `json:"personas"`
}

// Parse decodes seed JSON (embedded or loaded from disk).
func Parse(b []byte) (Seed, error) {
	var s Seed
	err := json.Unmarshal(b, &s)
	return s, err
}
