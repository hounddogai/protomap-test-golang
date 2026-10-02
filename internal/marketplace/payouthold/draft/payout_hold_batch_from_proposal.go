package draft

import (
	sellertierproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/proposal"
)

func SummarizeSellerTierProposalsForBatch(items []*sellertierproposal.SellerTierProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DerivePayoutHoldBatchesFromProposal(items []*sellertierproposal.SellerTierProposal) []*PayoutHoldBatch {
	out := []*PayoutHoldBatch{}
	for _, item := range items {
		derived := NewPayoutHoldBatch(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankPayoutHoldBatch(item *PayoutHoldBatch) float64 {
	return sellertierproposal.SellerTierExceptionWeight(5, true)
}
