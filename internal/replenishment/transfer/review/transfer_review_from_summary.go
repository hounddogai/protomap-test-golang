package review

import (
	demandgroup "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/group"
)

func SummarizeLenientDemandSummariesForReview(items []*demandgroup.LenientDemandSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveTransferReviewsFromSummary(items []*demandgroup.LenientDemandSummary) []*TransferReview {
	out := []*TransferReview{}
	for _, item := range items {
		derived := NewTransferReview(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeTransferReview(item *TransferReview) string {
	return demandgroup.LenientDemandForecastBucket(item.WeightedVolume())
}
