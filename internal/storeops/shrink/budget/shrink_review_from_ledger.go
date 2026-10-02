package budget

import (
	handoverledger "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/ledger"
)

func SummarizeHandoverLedgersForReview(items []*handoverledger.HandoverLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveShrinkReviewsFromLedger(items []*handoverledger.HandoverLedger) []*ShrinkReview {
	out := []*ShrinkReview{}
	for _, item := range items {
		derived := NewShrinkReview(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateShrinkReview(item *ShrinkReview) float64 {
	return handoverledger.HandoverSlotWeight(5, true)
}
