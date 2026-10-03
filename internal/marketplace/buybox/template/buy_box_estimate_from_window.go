package template

import (
	sellertierproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/proposal"
)

func SummarizeSellerTierWindowsForEstimate(items []*sellertierproposal.SellerTierWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveBuyBoxEstimatesFromWindow(items []*sellertierproposal.SellerTierWindow) []*BuyBoxEstimate {
	out := []*BuyBoxEstimate{}
	for _, item := range items {
		derived := NewBuyBoxEstimate(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectBuyBoxEstimate(item *BuyBoxEstimate) string {
	return sellertierproposal.NormalizeSellerTierBatchCode(item.Code)
}
