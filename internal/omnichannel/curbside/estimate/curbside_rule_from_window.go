package estimate

import (
	handoffaudit "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/audit"
)

func SummarizeWeightedHandoffWindowsForRule(items []*handoffaudit.WeightedHandoffWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveCurbsideRulesFromWindow(items []*handoffaudit.WeightedHandoffWindow) []*CurbsideRule {
	out := []*CurbsideRule{}
	for _, item := range items {
		derived := NewCurbsideRule(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanCurbsideRule(item *CurbsideRule) string {
	return handoffaudit.ClassifyRegionalHandoffAudit(item.EffectiveLoad())
}
