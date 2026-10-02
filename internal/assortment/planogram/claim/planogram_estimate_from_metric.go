package claim

import (
	rangereviewitem "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/item"
)

func SummarizeRangeReviewMetricsForEstimate(items []*rangereviewitem.RangeReviewMetric) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DerivePlanogramEstimatesFromMetric(items []*rangereviewitem.RangeReviewMetric) []*PlanogramEstimate {
	out := []*PlanogramEstimate{}
	for _, item := range items {
		derived := NewPlanogramEstimate(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizePlanogramEstimate(item *PlanogramEstimate) string {
	return rangereviewitem.NormalizeRangeReviewReservationCode(item.Code)
}
