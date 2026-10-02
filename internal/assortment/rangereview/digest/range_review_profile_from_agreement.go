package digest

import (
	planogramsummary "github.com/hounddogai/protomap-test-golang/internal/assortment/planogram/summary"
)

func SummarizeLenientPlanogramAgreementsForProfile(items []*planogramsummary.LenientPlanogramAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRangeReviewProfilesFromAgreement(items []*planogramsummary.LenientPlanogramAgreement) []*RangeReviewProfile {
	out := []*RangeReviewProfile{}
	for _, item := range items {
		derived := NewRangeReviewProfile(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeRangeReviewProfile(item *RangeReviewProfile) string {
	return planogramsummary.PlanogramExceptionBucket(item.NetValue())
}
