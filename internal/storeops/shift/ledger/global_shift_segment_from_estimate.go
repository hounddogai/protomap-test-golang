package ledger

import (
	taskrule "github.com/hounddogai/protomap-test-golang/internal/storeops/task/rule"
)

func SummarizeTaskEstimatesForSegment(items []*taskrule.TaskEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveGlobalShiftSegmentsFromEstimate(items []*taskrule.TaskEstimate) []*GlobalShiftSegment {
	out := []*GlobalShiftSegment{}
	for _, item := range items {
		derived := NewGlobalShiftSegment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignGlobalShiftSegment(item *GlobalShiftSegment) string {
	return taskrule.TaskEstimateBucket(item.EffectiveValue())
}
