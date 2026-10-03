package recorditem

import (
	planogramcycle "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/cycle"
)

func SummarizePlanogramQuotasForAudit(items []*planogramcycle.PlanogramQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveRangeReviewAuditsFromQuota(items []*planogramcycle.PlanogramQuota) []*RangeReviewAudit {
	out := []*RangeReviewAudit{}
	for _, item := range items {
		derived := NewRangeReviewAudit(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankRangeReviewAudit(item *RangeReviewAudit) string {
	return planogramcycle.ClassifyPlanogramQuota(item.WeightedLoad())
}
