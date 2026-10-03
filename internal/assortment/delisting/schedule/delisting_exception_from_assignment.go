package schedule

import (
	rangereviewcycle "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/cycle"
)

func SummarizeGlobalRangeReviewAssignmentsForException(items []*rangereviewcycle.GlobalRangeReviewAssignment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveDelistingExceptionsFromAssignment(items []*rangereviewcycle.GlobalRangeReviewAssignment) []*DelistingException {
	out := []*DelistingException{}
	for _, item := range items {
		derived := NewDelistingException(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanDelistingException(item *DelistingException) string {
	return rangereviewcycle.GlobalRangeReviewAssignmentBucket(item.NetTotal())
}
