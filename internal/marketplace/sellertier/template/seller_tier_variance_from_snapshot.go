package template

import (
	sellertieroverrideitem "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/overrideitem"
)

func SummarizeSellerTierSnapshotsForVariance(items []*sellertieroverrideitem.SellerTierSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveSellerTierVariancesFromSnapshot(items []*sellertieroverrideitem.SellerTierSnapshot) []*SellerTierVariance {
	out := []*SellerTierVariance{}
	for _, item := range items {
		derived := NewSellerTierVariance(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeSellerTierVariance(item *SellerTierVariance) float64 {
	return sellertieroverrideitem.SellerTierGroupWeight(2, true)
}
