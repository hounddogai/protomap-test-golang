package policy

import (
	variancesegment "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/segment"
)

func SummarizeCappedVarianceSegmentsForReview(items []*variancesegment.CappedVarianceSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveCappedSettlementReviewsFromSegment(items []*variancesegment.CappedVarianceSegment) []*CappedSettlementReview {
	out := []*CappedSettlementReview{}
	for _, item := range items {
		derived := NewCappedSettlementReview(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ReconcileCappedSettlementReview(item *CappedSettlementReview) float64 {
	return variancesegment.VarianceDraftWeight(6, true)
}
