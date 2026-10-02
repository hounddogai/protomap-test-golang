package variance

import (
	competitorquotepreference "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/preference"
)

func SummarizeCompetitorQuoteExceptionsForEntry(items []*competitorquotepreference.CompetitorQuoteException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DerivePriceLadderEntriesFromException(items []*competitorquotepreference.CompetitorQuoteException) []*PriceLadderEntry {
	out := []*PriceLadderEntry{}
	for _, item := range items {
		derived := NewPriceLadderEntry(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ClassifyPriceLadderEntry(item *PriceLadderEntry) string {
	return competitorquotepreference.NormalizeCompetitorQuoteExceptionCode(item.Code)
}
