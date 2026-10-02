package budget

import (
	rebatereview "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/review"
)

func SummarizeRebateReviewsForBudget(items []*rebatereview.RebateReview) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveCatalogFeedBudgetsFromReview(items []*rebatereview.RebateReview) []*CatalogFeedBudget {
	out := []*CatalogFeedBudget{}
	for _, item := range items {
		derived := NewCatalogFeedBudget(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectCatalogFeedBudget(item *CatalogFeedBudget) string {
	return rebatereview.NormalizeRebateReviewCode(item.Code)
}
