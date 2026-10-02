package draft

import (
	clearancerecorditem "github.com/hounddogai/protomap-test-golang/internal/pricingops/clearance/recorditem"
)

func SummarizeClearanceSlotsForDraft(items []*clearancerecorditem.ClearanceSlot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DerivePromoPlanDraftsFromSlot(items []*clearancerecorditem.ClearanceSlot) []*PromoPlanDraft {
	out := []*PromoPlanDraft{}
	for _, item := range items {
		derived := NewPromoPlanDraft(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectPromoPlanDraft(item *PromoPlanDraft) string {
	return clearancerecorditem.NormalizeClearanceRuleCode(item.Code)
}
