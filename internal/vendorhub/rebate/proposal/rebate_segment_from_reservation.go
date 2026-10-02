package proposal

import (
	disputethreshold "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/threshold"
)

func SummarizeDisputeReservationsForSegment(items []*disputethreshold.DisputeReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveRebateSegmentsFromReservation(items []*disputethreshold.DisputeReservation) []*RebateSegment {
	out := []*RebateSegment{}
	for _, item := range items {
		derived := NewRebateSegment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankRebateSegment(item *RebateSegment) string {
	return disputethreshold.ClassifyDisputeProfile(item.ProjectedValue())
}
