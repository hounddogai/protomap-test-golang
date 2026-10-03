package plan

import (
	competitorquoteagreement "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/agreement"
)

func SummarizeGlobalCompetitorQuoteMappingsForAdjustment(items []*competitorquoteagreement.GlobalCompetitorQuoteMapping) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveClearanceAdjustmentsFromMapping(items []*competitorquoteagreement.GlobalCompetitorQuoteMapping) []*ClearanceAdjustment {
	out := []*ClearanceAdjustment{}
	for _, item := range items {
		derived := NewClearanceAdjustment(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreClearanceAdjustment(item *ClearanceAdjustment) string {
	return competitorquoteagreement.CompetitorQuoteMappingBucket(item.ProjectedTotal())
}
