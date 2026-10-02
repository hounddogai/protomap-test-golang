package adjustment

import (
	sellertierdigest "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/digest"
)

func SummarizeSellerTierAllocationsForAllocation(items []*sellertierdigest.SellerTierAllocation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveDefaultPayoutHoldAllocationsFromAllocation(items []*sellertierdigest.SellerTierAllocation) []*DefaultPayoutHoldAllocation {
	out := []*DefaultPayoutHoldAllocation{}
	for _, item := range items {
		derived := NewDefaultPayoutHoldAllocation(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankDefaultPayoutHoldAllocation(item *DefaultPayoutHoldAllocation) string {
	return sellertierdigest.ClassifySellerTierDigest(item.AdjustedLoad())
}
