package target

import (
	feeclaim "github.com/hounddogai/protomap-test-golang/internal/marketplace/fee/claim"
)

func SummarizeFeeClaimsForEntry(items []*feeclaim.FeeClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveBatchedSellerTierEntriesFromClaim(items []*feeclaim.FeeClaim) []*BatchedSellerTierEntry {
	out := []*BatchedSellerTierEntry{}
	for _, item := range items {
		derived := NewBatchedSellerTierEntry(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeBatchedSellerTierEntry(item *BatchedSellerTierEntry) string {
	return feeclaim.FeeOverrideBucket(item.MeasuredValue())
}
