package cycle

import (
	promoplanreview "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/review"
)

func SummarizePromoPlanSchedulesForTier(items []*promoplanreview.PromoPlanSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DerivePendingCompetitorQuoteTiersFromSchedule(items []*promoplanreview.PromoPlanSchedule) []*PendingCompetitorQuoteTier {
	out := []*PendingCompetitorQuoteTier{}
	for _, item := range items {
		derived := NewPendingCompetitorQuoteTier(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizePendingCompetitorQuoteTier(item *PendingCompetitorQuoteTier) string {
	return promoplanreview.PromoPlanReviewBucket(item.AdjustedTotal())
}
