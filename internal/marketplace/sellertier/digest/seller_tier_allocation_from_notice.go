package digest

import (
	sellertieradjustment "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/adjustment"
)

func SummarizeSellerTierNoticesForAllocation(items []*sellertieradjustment.SellerTierNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedTotal()
	}
	return totals
}

func DeriveSellerTierAllocationsFromNotice(items []*sellertieradjustment.SellerTierNotice) []*SellerTierAllocation {
	out := []*SellerTierAllocation{}
	for _, item := range items {
		derived := NewSellerTierAllocation(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankSellerTierAllocation(item *SellerTierAllocation) string {
	return sellertieradjustment.NormalizeBatchedSellerTierScoreCode(item.Code)
}
