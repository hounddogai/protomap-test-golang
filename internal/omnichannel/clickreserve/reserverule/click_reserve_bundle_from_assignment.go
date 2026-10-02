package reserverule

import (
	clickreservetier "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/tier"
)

func SummarizeClickReserveAssignmentsForBundle(items []*clickreservetier.ClickReserveAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveClickReserveBundlesFromAssignment(items []*clickreservetier.ClickReserveAssignment) []*ClickReserveBundle {
	out := []*ClickReserveBundle{}
	for _, item := range items {
		derived := NewClickReserveBundle(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeClickReserveBundle(item *ClickReserveBundle) string {
	return clickreservetier.ClassifyClickReserveQuota(item.MeasuredValue())
}
