package cycle

import (
	rangereviewplan "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/plan"
)

func SummarizeScheduledRangeReviewDigestsForQuota(items []*rangereviewplan.ScheduledRangeReviewDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DerivePlanogramQuotasFromDigest(items []*rangereviewplan.ScheduledRangeReviewDigest) []*PlanogramQuota {
	out := []*PlanogramQuota{}
	for _, item := range items {
		derived := NewPlanogramQuota(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectPlanogramQuota(item *PlanogramQuota) string {
	return rangereviewplan.ScheduledRangeReviewDigestBucket(item.EffectiveValue())
}
