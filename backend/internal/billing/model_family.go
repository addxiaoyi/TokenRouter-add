package billing

import (
	"math"
	"sort"
	"strings"

	"github.com/TokenFlux/TokenRouter/internal/pkg/apperror"
)

// model_family.go classifies billed model names into subscription model
// families and validates per-plan, per-group family rate overrides.
//
// A family rate replaces the plan group rate for models in that family
// (family > group > command default). Classification is deliberately
// name-based and alias-tolerant: vendor prefixes, separators, casing and
// suffixes such as "-free" or "[free]" do not change the family, and the
// first recognised family token in the name wins. Models matching no known
// family classify as ModelFamilyOther, so an explicit "other" rate acts as
// the unclassified rate while a missing one falls back to the group rate.

const (
	ModelFamilyGPT      = "gpt"      // GPT and Codex models
	ModelFamilyClaude   = "claude"   // Claude models
	ModelFamilyDomestic = "domestic" // DeepSeek, GLM, Kimi and MiniMax models
	ModelFamilyGrok     = "grok"     // Grok models
	ModelFamilyOther    = "other"    // every model outside the families above
)

// ModelFamilies lists every configurable family in display order.
var ModelFamilies = []string{
	ModelFamilyGPT,
	ModelFamilyClaude,
	ModelFamilyDomestic,
	ModelFamilyGrok,
	ModelFamilyOther,
}

// PlanGroupModelFamilyRate is one configured subscription rate for a
// (plan, group, model family) triple. The plan identity is carried by the
// owning SubscriptionPlan; storage keys rows by all three values.
type PlanGroupModelFamilyRate struct {
	GroupID        int64   `json:"group_id"`        // covered group identifier
	ModelFamily    string  `json:"model_family"`    // classified model family
	RateMultiplier float64 `json:"rate_multiplier"` // subscription deduction multiplier
}

// IsModelFamily reports whether family is a configurable family code.
func IsModelFamily(family string) bool {
	for _, known := range ModelFamilies {
		if family == known {
			return true
		}
	}
	return false
}

// ModelFamilyOf classifies a billed model name. Empty and unrecognised
// names return ModelFamilyOther.
func ModelFamilyOf(model string) string {
	for _, token := range modelNameTokens(model) {
		if family := modelTokenFamily(token); family != "" {
			return family
		}
	}
	return ModelFamilyOther
}

// modelNameTokens lowercases the name and splits it on every
// non-alphanumeric byte, so "openai/GPT-6.3-Sol[free]" yields
// [openai gpt 6 3 sol free].
func modelNameTokens(model string) []string {
	return strings.FieldsFunc(strings.ToLower(strings.TrimSpace(model)), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}

// modelTokenFamily maps one name token to its family, or "" when the token
// names no known family. Prefix matches cover fused spellings such as
// "gpt5", "glm53" and "claudeopus".
func modelTokenFamily(token string) string {
	switch {
	case hasAnyPrefix(token, "gpt", "chatgpt", "codex"):
		return ModelFamilyGPT
	case token == "o1" || token == "o3" || token == "o4":
		// OpenAI o-series reasoning models bill with the GPT family.
		return ModelFamilyGPT
	case hasAnyPrefix(token, "claude", "opus", "sonnet", "haiku", "fable", "mythos"):
		return ModelFamilyClaude
	case hasAnyPrefix(token, "deepseek", "glm", "chatglm", "kimi", "moonshot", "minimax"):
		return ModelFamilyDomestic
	case hasAnyPrefix(token, "grok"):
		return ModelFamilyGrok
	}
	return ""
}

func hasAnyPrefix(token string, prefixes ...string) bool {
	for _, prefix := range prefixes {
		if strings.HasPrefix(token, prefix) {
			return true
		}
	}
	return false
}

// NormalizePlanGroupModelFamilyRates returns the rates that apply to the
// selected groups, in group then family display order. Entries for
// unselected or nonpositive groups are discarded before validation, like
// group rates; a retained entry needs a known family and a positive finite
// rate. A repeated (group, family) pair keeps the last supplied rate.
func NormalizePlanGroupModelFamilyRates(groupIDs []int64, rates []PlanGroupModelFamilyRate) ([]PlanGroupModelFamilyRate, error) {
	selected := make(map[int64]struct{}, len(groupIDs))
	for _, groupID := range groupIDs {
		if groupID > 0 {
			selected[groupID] = struct{}{}
		}
	}
	byKey := make(map[[2]any]PlanGroupModelFamilyRate, len(rates))
	for _, rate := range rates {
		if rate.GroupID <= 0 {
			continue
		}
		if _, ok := selected[rate.GroupID]; !ok {
			continue
		}
		family := strings.ToLower(strings.TrimSpace(rate.ModelFamily))
		if !IsModelFamily(family) {
			return nil, apperror.BadRequest("PLAN_MODEL_FAMILY_INVALID", "plan model family must be one of gpt, claude, domestic, grok, other")
		}
		if rate.RateMultiplier <= 0 || math.IsNaN(rate.RateMultiplier) || math.IsInf(rate.RateMultiplier, 0) {
			return nil, apperror.BadRequest("PLAN_MODEL_FAMILY_RATE_INVALID", "plan model family rate multiplier must be > 0")
		}
		byKey[[2]any{rate.GroupID, family}] = PlanGroupModelFamilyRate{
			GroupID:        rate.GroupID,
			ModelFamily:    family,
			RateMultiplier: rate.RateMultiplier,
		}
	}
	out := make([]PlanGroupModelFamilyRate, 0, len(byKey))
	for _, rate := range byKey {
		out = append(out, rate)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].GroupID != out[j].GroupID {
			return out[i].GroupID < out[j].GroupID
		}
		return modelFamilyOrder(out[i].ModelFamily) < modelFamilyOrder(out[j].ModelFamily)
	})
	return out, nil
}

func modelFamilyOrder(family string) int {
	for i, known := range ModelFamilies {
		if family == known {
			return i
		}
	}
	return len(ModelFamilies)
}

// PlanModelFamilyRateMultiplier reads the plan's positive family rate for
// one group and billed model name. Missing plans, groups or entries return
// false so callers fall back to the group rate, then the command default.
func PlanModelFamilyRateMultiplier(plan *SubscriptionPlan, groupID int64, model string) (float64, bool) {
	if plan == nil || groupID <= 0 {
		return 0, false
	}
	return ModelFamilyRateMultiplier(plan.GroupModelFamilyRateMultipliers, groupID, model)
}

// ModelFamilyRateMultiplier reads a positive configured rate for the
// model's family within one group from a rate list.
func ModelFamilyRateMultiplier(rates []PlanGroupModelFamilyRate, groupID int64, model string) (float64, bool) {
	if groupID <= 0 {
		return 0, false
	}
	family := ModelFamilyOf(model)
	for _, rate := range rates {
		if rate.GroupID == groupID && rate.ModelFamily == family && rate.RateMultiplier > 0 {
			return rate.RateMultiplier, true
		}
	}
	return 0, false
}

// ClonePlanGroupModelFamilyRates copies a rate list, allocating an empty
// slice for empty input so JSON responses render [] instead of null.
func ClonePlanGroupModelFamilyRates(rates []PlanGroupModelFamilyRate) []PlanGroupModelFamilyRate {
	out := make([]PlanGroupModelFamilyRate, len(rates))
	copy(out, rates)
	return out
}
