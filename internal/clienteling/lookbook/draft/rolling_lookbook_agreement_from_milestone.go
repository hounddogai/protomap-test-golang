package draft

import (
	lookbooksummary "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/summary"
)

func SummarizeLookbookMilestonesForAgreement(items []*lookbooksummary.LookbookMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveRollingLookbookAgreementsFromMilestone(items []*lookbooksummary.LookbookMilestone) []*RollingLookbookAgreement {
	out := []*RollingLookbookAgreement{}
	for _, item := range items {
		derived := NewRollingLookbookAgreement(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputeRollingLookbookAgreement(item *RollingLookbookAgreement) float64 {
	return lookbooksummary.LookbookSummaryWeight(5, true)
}
