package proposal

import (
	competitorquoteschedule "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/schedule"
)

func SummarizeCompetitorQuoteDigestsForMilestone(items []*competitorquoteschedule.CompetitorQuoteDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePriceLadderMilestonesFromDigest(items []*competitorquoteschedule.CompetitorQuoteDigest) []*PriceLadderMilestone {
	out := []*PriceLadderMilestone{}
	for _, item := range items {
		derived := NewPriceLadderMilestone(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizePriceLadderMilestone(item *PriceLadderMilestone) string {
	return competitorquoteschedule.NormalizeCompetitorQuoteSegmentCode(item.Code)
}
