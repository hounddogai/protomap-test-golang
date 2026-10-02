package metric

import (
	clickreserveadjustment "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/adjustment"
)

func SummarizeStrictClickReserveEstimatesForRollup(items []*clickreserveadjustment.StrictClickReserveEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveRegionalCurbsideRollupsFromEstimate(items []*clickreserveadjustment.StrictClickReserveEstimate) []*RegionalCurbsideRollup {
	out := []*RegionalCurbsideRollup{}
	for _, item := range items {
		derived := NewRegionalCurbsideRollup(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanRegionalCurbsideRollup(item *RegionalCurbsideRollup) float64 {
	return clickreserveadjustment.ClickReserveAdjustmentWeight(6, true)
}
