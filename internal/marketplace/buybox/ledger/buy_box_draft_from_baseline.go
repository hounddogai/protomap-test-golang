package ledger

import (
	commissionforecast "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/forecast"
)

func SummarizeCommissionBaselinesForDraft(items []*commissionforecast.CommissionBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveBuyBoxDraftsFromBaseline(items []*commissionforecast.CommissionBaseline) []*BuyBoxDraft {
	out := []*BuyBoxDraft{}
	for _, item := range items {
		derived := NewBuyBoxDraft(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileBuyBoxDraft(item *BuyBoxDraft) string {
	return commissionforecast.CommissionBaselineBucket(item.EffectiveValue())
}
