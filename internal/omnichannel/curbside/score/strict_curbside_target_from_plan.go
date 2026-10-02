package score

import (
	shipfromstoreplan "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/plan"
)

func SummarizeShipFromStorePlansForTarget(items []*shipfromstoreplan.ShipFromStorePlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveStrictCurbsideTargetsFromPlan(items []*shipfromstoreplan.ShipFromStorePlan) []*StrictCurbsideTarget {
	out := []*StrictCurbsideTarget{}
	for _, item := range items {
		derived := NewStrictCurbsideTarget(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyStrictCurbsideTarget(item *StrictCurbsideTarget) string {
	return shipfromstoreplan.ClassifyShipFromStorePlan(item.MeasuredValue())
}
