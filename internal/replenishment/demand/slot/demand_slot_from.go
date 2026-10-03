package slot

import (
	demandpolicy "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/policy"
)

func SummarizeDemandPoliciesForSlot(items []*demandpolicy.DemandPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDemandSlotsFromPolicy(items []*demandpolicy.DemandPolicy) []*DemandSlot {
	out := []*DemandSlot{}
	for _, item := range items {
		derived := NewDemandSlot(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankDemandSlot(item *DemandSlot) string {
	return demandpolicy.PrimaryDemandMetricBucket(item.AdjustedValue())
}
