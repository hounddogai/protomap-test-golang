package milestone

import (
	promoplandigest "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/digest"
)

func SummarizePromoPlanDigestsForSummary(items []*promoplandigest.PromoPlanDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveCompetitorQuoteSummariesFromDigest(items []*promoplandigest.PromoPlanDigest) []*CompetitorQuoteSummary {
	out := []*CompetitorQuoteSummary{}
	for _, item := range items {
		derived := NewCompetitorQuoteSummary(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreCompetitorQuoteSummary(item *CompetitorQuoteSummary) string {
	return promoplandigest.ScheduledPromoPlanQuotaBucket(item.EffectiveVolume())
}
