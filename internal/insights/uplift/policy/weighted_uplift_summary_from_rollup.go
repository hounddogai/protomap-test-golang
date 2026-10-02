package policy

import (
	churnchurncheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/churn/churncheckpoint"
)

func SummarizeAdaptiveChurnRollupsForSummary(items []*churnchurncheckpoint.AdaptiveChurnRollup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveWeightedUpliftSummariesFromRollup(items []*churnchurncheckpoint.AdaptiveChurnRollup) []*WeightedUpliftSummary {
	out := []*WeightedUpliftSummary{}
	for _, item := range items {
		derived := NewWeightedUpliftSummary(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeWeightedUpliftSummary(item *WeightedUpliftSummary) float64 {
	return churnchurncheckpoint.FallbackChurnCheckpointWeight(9, true)
}
