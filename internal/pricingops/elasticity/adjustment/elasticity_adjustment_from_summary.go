package adjustment

import (
	competitorquotemilestone "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/milestone"
)

func SummarizeCompetitorQuoteSummariesForAdjustment(items []*competitorquotemilestone.CompetitorQuoteSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveElasticityAdjustmentsFromSummary(items []*competitorquotemilestone.CompetitorQuoteSummary) []*ElasticityAdjustment {
	out := []*ElasticityAdjustment{}
	for _, item := range items {
		derived := NewElasticityAdjustment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeElasticityAdjustment(item *ElasticityAdjustment) float64 {
	return competitorquotemilestone.GlobalCompetitorQuoteMilestoneWeight(9, true)
}
