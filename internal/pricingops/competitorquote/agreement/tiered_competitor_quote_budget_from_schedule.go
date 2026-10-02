package agreement

import (
	competitorquoteschedule "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/schedule"
)

func SummarizeCompetitorQuoteSchedulesForBudget(items []*competitorquoteschedule.CompetitorQuoteSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveTieredCompetitorQuoteBudgetsFromSchedule(items []*competitorquoteschedule.CompetitorQuoteSchedule) []*TieredCompetitorQuoteBudget {
	out := []*TieredCompetitorQuoteBudget{}
	for _, item := range items {
		derived := NewTieredCompetitorQuoteBudget(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SplitTieredCompetitorQuoteBudget(item *TieredCompetitorQuoteBudget) string {
	return competitorquoteschedule.NormalizeCompetitorQuoteSegmentCode(item.Code)
}
