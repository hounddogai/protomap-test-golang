package threshold

import (
	cohortmilestone "github.com/hounddogai/protomap-test-golang/internal/insights/cohort/milestone"
)

func SummarizeBatchedCohortMilestonesForReview(items []*cohortmilestone.BatchedCohortMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveRegionalChurnReviewsFromMilestone(items []*cohortmilestone.BatchedCohortMilestone) []*RegionalChurnReview {
	out := []*RegionalChurnReview{}
	for _, item := range items {
		derived := NewRegionalChurnReview(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchRegionalChurnReview(item *RegionalChurnReview) string {
	return cohortmilestone.ClassifyBatchedCohortMilestone(item.ProjectedVolume())
}
