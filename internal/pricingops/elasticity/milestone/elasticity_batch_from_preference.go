package milestone

import (
	competitorquoteestimate "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/estimate"
)

func SummarizeWeightedCompetitorQuotePreferencesForBatch(items []*competitorquoteestimate.WeightedCompetitorQuotePreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveElasticityBatchesFromPreference(items []*competitorquoteestimate.WeightedCompetitorQuotePreference) []*ElasticityBatch {
	out := []*ElasticityBatch{}
	for _, item := range items {
		derived := NewElasticityBatch(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeElasticityBatch(item *ElasticityBatch) float64 {
	return competitorquoteestimate.CompetitorQuoteThresholdWeight(2, true)
}
