package cli

import (
	"testing"

	"github.com/akynte/boundedcode/internal/config"
	"github.com/akynte/boundedcode/internal/model"
)

// TestTurnThinkingBudget pins the per-turn reasoning budget resolution: the
// profile's server.reasoning_budget wins (it is the model's own cap, and in
// external mode the only cap that applies), else the configured default, else
// no budget.
func TestTurnThinkingBudget(t *testing.T) {
	p := model.Profile{}
	p.Server.ReasoningBudget = 4096
	if got := turnThinkingBudget(p, config.InferenceConfig{ThinkingBudget: 1000}); got != 4096 {
		t.Fatalf("turnThinkingBudget = %d; want the profile's 4096", got)
	}
	if got := turnThinkingBudget(model.Profile{}, config.InferenceConfig{ThinkingBudget: 24000}); got != 24000 {
		t.Fatalf("turnThinkingBudget = %d; want the config default 24000", got)
	}
	if got := turnThinkingBudget(model.Profile{}, config.InferenceConfig{}); got != 0 {
		t.Fatalf("turnThinkingBudget = %d; want 0 (no budget)", got)
	}
}
