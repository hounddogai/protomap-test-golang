package profile

import (
	competitorquoterecorditem "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/recorditem"
)

func SummarizeCompetitorQuoteDraftsForTarget(items []*competitorquoterecorditem.CompetitorQuoteDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveTieredPromoPlanTargetsFromDraft(items []*competitorquoterecorditem.CompetitorQuoteDraft) []*TieredPromoPlanTarget {
	out := []*TieredPromoPlanTarget{}
	for _, item := range items {
		derived := NewTieredPromoPlanTarget(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateTieredPromoPlanTarget(item *TieredPromoPlanTarget) string {
	return competitorquoterecorditem.FallbackCompetitorQuoteThresholdBucket(item.ProjectedVolume())
}
