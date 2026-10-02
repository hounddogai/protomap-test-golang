package window

import (
	funnelsegment "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/segment"
)

func SummarizePrimaryFunnelSegmentsForMilestone(items []*funnelsegment.PrimaryFunnelSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveFunnelMilestonesFromSegment(items []*funnelsegment.PrimaryFunnelSegment) []*FunnelMilestone {
	out := []*FunnelMilestone{}
	for _, item := range items {
		derived := NewFunnelMilestone(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileFunnelMilestone(item *FunnelMilestone) string {
	return funnelsegment.NormalizeFunnelScheduleCode(item.Code)
}
