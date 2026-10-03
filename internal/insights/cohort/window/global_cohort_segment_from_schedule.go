package window

import (
	attributionrollup "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/rollup"
)

func SummarizeAttributionSchedulesForSegment(items []*attributionrollup.AttributionSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveGlobalCohortSegmentsFromSchedule(items []*attributionrollup.AttributionSchedule) []*GlobalCohortSegment {
	out := []*GlobalCohortSegment{}
	for _, item := range items {
		derived := NewGlobalCohortSegment(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreGlobalCohortSegment(item *GlobalCohortSegment) string {
	return attributionrollup.AttributionScheduleBucket(item.WeightedVolume())
}
