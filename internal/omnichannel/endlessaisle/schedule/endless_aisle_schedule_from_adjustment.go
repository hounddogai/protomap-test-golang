package schedule

import (
	curbsidebudget "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/budget"
)

func SummarizeCurbsideAdjustmentsForSchedule(items []*curbsidebudget.CurbsideAdjustment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveEndlessAisleSchedulesFromAdjustment(items []*curbsidebudget.CurbsideAdjustment) []*EndlessAisleSchedule {
	out := []*EndlessAisleSchedule{}
	for _, item := range items {
		derived := NewEndlessAisleSchedule(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SummarizeEndlessAisleSchedule(item *EndlessAisleSchedule) string {
	return curbsidebudget.CurbsideTierBucket(item.ProjectedVolume())
}
