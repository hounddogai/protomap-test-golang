package request

import (
	promoplansegment "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/segment"
)

func SummarizeManualPromoPlanSegmentsForTarget(items []*promoplansegment.ManualPromoPlanSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePrimaryCompetitorQuoteTargetsFromSegment(items []*promoplansegment.ManualPromoPlanSegment) []*PrimaryCompetitorQuoteTarget {
	out := []*PrimaryCompetitorQuoteTarget{}
	for _, item := range items {
		derived := NewPrimaryCompetitorQuoteTarget(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectPrimaryCompetitorQuoteTarget(item *PrimaryCompetitorQuoteTarget) string {
	return promoplansegment.ClassifyPromoPlanWindow(item.EffectiveTotal())
}
