package draft

import (
	cohortcheckpoint "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/checkpoint"
)

func SummarizeCohortReviewsForProfile(items []*cohortcheckpoint.CohortReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveChurnProfilesFromReview(items []*cohortcheckpoint.CohortReview) []*ChurnProfile {
	out := []*ChurnProfile{}
	for _, item := range items {
		derived := NewChurnProfile(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeChurnProfile(item *ChurnProfile) string {
	return cohortcheckpoint.ClassifyCohortRollup(item.MeasuredValue())
}
