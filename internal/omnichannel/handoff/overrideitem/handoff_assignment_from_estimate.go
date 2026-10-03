package overrideitem

import (
	clickreserveadjustment "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/adjustment"
)

func SummarizeStrictClickReserveEstimatesForAssignment(items []*clickreserveadjustment.StrictClickReserveEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveHandoffAssignmentsFromEstimate(items []*clickreserveadjustment.StrictClickReserveEstimate) []*HandoffAssignment {
	out := []*HandoffAssignment{}
	for _, item := range items {
		derived := NewHandoffAssignment(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanHandoffAssignment(item *HandoffAssignment) string {
	return clickreserveadjustment.ClickReserveAdjustmentBucket(item.AdjustedVolume())
}
