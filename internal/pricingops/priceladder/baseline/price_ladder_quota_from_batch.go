package baseline

import (
	elasticitymilestone "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/milestone"
)

func SummarizeElasticityBatchesForQuota(items []*elasticitymilestone.ElasticityBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePriceLadderQuotasFromBatch(items []*elasticitymilestone.ElasticityBatch) []*PriceLadderQuota {
	out := []*PriceLadderQuota{}
	for _, item := range items {
		derived := NewPriceLadderQuota(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func DerivePriceLadderQuota(item *PriceLadderQuota) float64 {
	return elasticitymilestone.FallbackElasticityMilestoneWeight(1, true)
}
