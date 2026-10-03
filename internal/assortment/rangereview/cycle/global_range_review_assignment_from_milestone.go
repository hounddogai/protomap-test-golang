package cycle

import (
	rangereviewclaim "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/claim"
)

func SummarizeRangeReviewMilestonesForAssignment(items []*rangereviewclaim.RangeReviewMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveGlobalRangeReviewAssignmentsFromMilestone(items []*rangereviewclaim.RangeReviewMilestone) []*GlobalRangeReviewAssignment {
	out := []*GlobalRangeReviewAssignment{}
	for _, item := range items {
		derived := NewGlobalRangeReviewAssignment(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeGlobalRangeReviewAssignment(item *GlobalRangeReviewAssignment) string {
	return rangereviewclaim.ClassifyRangeReviewClaim(item.EffectiveExposure())
}
