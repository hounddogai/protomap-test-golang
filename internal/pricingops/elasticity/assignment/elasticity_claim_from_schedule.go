package assignment

import (
	competitorquoteschedule "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/schedule"
)

func SummarizeCompetitorQuoteSchedulesForClaim(items []*competitorquoteschedule.CompetitorQuoteSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveElasticityClaimsFromSchedule(items []*competitorquoteschedule.CompetitorQuoteSchedule) []*ElasticityClaim {
	out := []*ElasticityClaim{}
	for _, item := range items {
		derived := NewElasticityClaim(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitElasticityClaim(item *ElasticityClaim) string {
	return competitorquoteschedule.NormalizeCompetitorQuoteSegmentCode(item.Code)
}
