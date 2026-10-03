package policy

import (
	shiftdraft "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/draft"
)

func SummarizeRegionalShiftTargetsForPolicy(items []*shiftdraft.RegionalShiftTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveMarkdownPoliciesFromTarget(items []*shiftdraft.RegionalShiftTarget) []*MarkdownPolicy {
	out := []*MarkdownPolicy{}
	for _, item := range items {
		derived := NewMarkdownPolicy(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanMarkdownPolicy(item *MarkdownPolicy) string {
	return shiftdraft.NormalizeRegionalShiftTargetCode(item.Code)
}
