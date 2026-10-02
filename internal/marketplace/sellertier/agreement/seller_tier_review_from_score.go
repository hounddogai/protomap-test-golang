package agreement

import (
	commissionsummary "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/summary"
)

func SummarizeStrictCommissionScoresForReview(items []*commissionsummary.StrictCommissionScore) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveSellerTierReviewsFromScore(items []*commissionsummary.StrictCommissionScore) []*SellerTierReview {
	out := []*SellerTierReview{}
	for _, item := range items {
		derived := NewSellerTierReview(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceSellerTierReview(item *SellerTierReview) float64 {
	return commissionsummary.StrictCommissionScoreWeight(9, true)
}
