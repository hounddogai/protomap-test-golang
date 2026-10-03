package window

import (
	outreachquota "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/quota"
)

func SummarizeOutreachReservationsForMilestone(items []*outreachquota.OutreachReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveStylistMilestonesFromReservation(items []*outreachquota.OutreachReservation) []*StylistMilestone {
	out := []*StylistMilestone{}
	for _, item := range items {
		derived := NewStylistMilestone(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanStylistMilestone(item *StylistMilestone) string {
	return outreachquota.OutreachThresholdBucket(item.ProjectedVolume())
}
