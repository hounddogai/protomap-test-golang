package slot

import (
	handoffrule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/rule"
)

func SummarizeHandoffNoticesForRollup(items []*handoffrule.HandoffNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveEndlessAisleRollupsFromNotice(items []*handoffrule.HandoffNotice) []*EndlessAisleRollup {
	out := []*EndlessAisleRollup{}
	for _, item := range items {
		derived := NewEndlessAisleRollup(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitEndlessAisleRollup(item *EndlessAisleRollup) string {
	return handoffrule.ClassifyHandoffReservation(item.MeasuredValue())
}
