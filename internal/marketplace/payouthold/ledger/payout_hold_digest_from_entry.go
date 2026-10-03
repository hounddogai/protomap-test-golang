package ledger

import (
	sellertiertarget "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/target"
)

func SummarizeBatchedSellerTierEntriesForDigest(items []*sellertiertarget.BatchedSellerTierEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePayoutHoldDigestsFromEntry(items []*sellertiertarget.BatchedSellerTierEntry) []*PayoutHoldDigest {
	out := []*PayoutHoldDigest{}
	for _, item := range items {
		derived := NewPayoutHoldDigest(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergePayoutHoldDigest(item *PayoutHoldDigest) string {
	return sellertiertarget.NormalizeSellerTierTargetCode(item.Code)
}
