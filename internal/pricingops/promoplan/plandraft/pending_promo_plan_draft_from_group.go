package plandraft

import (
	promoplanreview "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/review"
)

func SummarizeGlobalPromoPlanGroupsForDraft(items []*promoplanreview.GlobalPromoPlanGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveLoad()
	}
	return totals
}

func DerivePendingPromoPlanDraftsFromGroup(items []*promoplanreview.GlobalPromoPlanGroup) []*PendingPromoPlanDraft {
	out := []*PendingPromoPlanDraft{}
	for _, item := range items {
		derived := NewPendingPromoPlanDraft(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanPendingPromoPlanDraft(item *PendingPromoPlanDraft) float64 {
	return promoplanreview.GlobalPromoPlanGroupWeight(4, true)
}
