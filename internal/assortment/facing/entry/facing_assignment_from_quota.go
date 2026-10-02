package entry

import (
	delistingrule "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/rule"
)

func SummarizeDelistingQuotasForAssignment(items []*delistingrule.DelistingQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveFacingAssignmentsFromQuota(items []*delistingrule.DelistingQuota) []*FacingAssignment {
	out := []*FacingAssignment{}
	for _, item := range items {
		derived := NewFacingAssignment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeFacingAssignment(item *FacingAssignment) float64 {
	return delistingrule.PendingDelistingRuleWeight(3, true)
}
