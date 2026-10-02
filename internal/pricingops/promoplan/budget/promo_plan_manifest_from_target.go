package budget

import (
	competitorquotemilestone "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/milestone"
)

func SummarizeCompetitorQuoteTargetsForManifest(items []*competitorquotemilestone.CompetitorQuoteTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DerivePromoPlanManifestsFromTarget(items []*competitorquotemilestone.CompetitorQuoteTarget) []*PromoPlanManifest {
	out := []*PromoPlanManifest{}
	for _, item := range items {
		derived := NewPromoPlanManifest(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitPromoPlanManifest(item *PromoPlanManifest) float64 {
	return competitorquotemilestone.GlobalCompetitorQuoteMilestoneWeight(8, true)
}
