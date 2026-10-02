package digest

import (
	competitorquotemilestone "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/milestone"
)

func SummarizeGlobalCompetitorQuoteBaselinesForAssignment(items []*competitorquotemilestone.GlobalCompetitorQuoteBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveFallbackClearanceAssignmentsFromBaseline(items []*competitorquotemilestone.GlobalCompetitorQuoteBaseline) []*FallbackClearanceAssignment {
	out := []*FallbackClearanceAssignment{}
	for _, item := range items {
		derived := NewFallbackClearanceAssignment(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileFallbackClearanceAssignment(item *FallbackClearanceAssignment) float64 {
	return competitorquotemilestone.GlobalCompetitorQuoteMilestoneWeight(5, true)
}
