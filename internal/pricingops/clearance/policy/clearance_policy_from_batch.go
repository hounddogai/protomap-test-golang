package policy

import (
	elasticitymilestone "github.com/hounddogai/protomap-test-golang/internal/pricingops/elasticity/milestone"
)

func SummarizeElasticityBatchesForPolicy(items []*elasticitymilestone.ElasticityBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DeriveClearancePoliciesFromBatch(items []*elasticitymilestone.ElasticityBatch) []*ClearancePolicy {
	out := []*ClearancePolicy{}
	for _, item := range items {
		derived := NewClearancePolicy(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeClearancePolicy(item *ClearancePolicy) string {
	return elasticitymilestone.ClassifyElasticityEntry(item.AdjustedLoad())
}
