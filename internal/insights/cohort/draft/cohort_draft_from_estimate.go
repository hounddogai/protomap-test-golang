package draft

import (
	attributionoverrideitem "github.com/hounddogai/protomap-test-golang/internal/insights/attribution/overrideitem"
)

func SummarizeAttributionEstimatesForDraft(items []*attributionoverrideitem.AttributionEstimate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveCohortDraftsFromEstimate(items []*attributionoverrideitem.AttributionEstimate) []*CohortDraft {
	out := []*CohortDraft{}
	for _, item := range items {
		derived := NewCohortDraft(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignCohortDraft(item *CohortDraft) string {
	return attributionoverrideitem.BatchedAttributionSnapshotBucket(item.EffectiveTotal())
}
