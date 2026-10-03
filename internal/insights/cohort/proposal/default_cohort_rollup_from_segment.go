package proposal

import (
	churnsegment "github.com/hounddogai/protomap-test-golang/internal/insights/churn/segment"
)

func SummarizeChurnSegmentsForRollup(items []*churnsegment.ChurnSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveDefaultCohortRollupsFromSegment(items []*churnsegment.ChurnSegment) []*DefaultCohortRollup {
	out := []*DefaultCohortRollup{}
	for _, item := range items {
		derived := NewDefaultCohortRollup(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankDefaultCohortRollup(item *DefaultCohortRollup) string {
	return churnsegment.ClassifyChurnSegment(item.MeasuredValue())
}
