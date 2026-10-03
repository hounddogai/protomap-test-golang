package schedule

import (
	competitorquotecycle "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/cycle"
)

func SummarizeCompetitorQuoteNoticesForEntry(items []*competitorquotecycle.CompetitorQuoteNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveWeightedElasticityEntriesFromNotice(items []*competitorquotecycle.CompetitorQuoteNotice) []*WeightedElasticityEntry {
	out := []*WeightedElasticityEntry{}
	for _, item := range items {
		derived := NewWeightedElasticityEntry(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitWeightedElasticityEntry(item *WeightedElasticityEntry) string {
	return competitorquotecycle.CompetitorQuoteNoticeBucket(item.EffectiveExposure())
}
