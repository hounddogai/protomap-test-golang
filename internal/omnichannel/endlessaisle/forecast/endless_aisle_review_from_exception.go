package forecast

import (
	clickreserveledger "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/ledger"
)

func SummarizeClickReserveExceptionsForReview(items []*clickreserveledger.ClickReserveException) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveEndlessAisleReviewsFromException(items []*clickreserveledger.ClickReserveException) []*EndlessAisleReview {
	out := []*EndlessAisleReview{}
	for _, item := range items {
		derived := NewEndlessAisleReview(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ApplyEndlessAisleReview(item *EndlessAisleReview) string {
	return clickreserveledger.ClassifyCappedClickReserveException(item.EffectiveLoad())
}
