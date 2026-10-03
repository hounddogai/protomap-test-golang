package budget

import (
	stylistbudget "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/budget"
)

func SummarizeStylistSummariesForBudget(items []*stylistbudget.StylistSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveWishlistBudgetsFromSummary(items []*stylistbudget.StylistSummary) []*WishlistBudget {
	out := []*WishlistBudget{}
	for _, item := range items {
		derived := NewWishlistBudget(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func BalanceWishlistBudget(item *WishlistBudget) string {
	return stylistbudget.StylistSummaryBucket(item.NetLoad())
}
