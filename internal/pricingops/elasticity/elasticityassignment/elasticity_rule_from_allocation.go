package elasticityassignment

import (
	clearancerecorditem "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/recorditem"
)

func SummarizeClearanceAllocationsForRule(items []*clearancerecorditem.ClearanceAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveElasticityRulesFromAllocation(items []*clearancerecorditem.ClearanceAllocation) []*ElasticityRule {
	out := []*ElasticityRule{}
	for _, item := range items {
		derived := NewElasticityRule(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitElasticityRule(item *ElasticityRule) float64 {
	return clearancerecorditem.ClearanceRecordWeight(8, true)
}
