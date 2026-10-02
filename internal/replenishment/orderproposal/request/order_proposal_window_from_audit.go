package request

import (
	demandtier "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/tier"
)

func SummarizeStrictDemandAuditsForWindow(items []*demandtier.StrictDemandAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveOrderProposalWindowsFromAudit(items []*demandtier.StrictDemandAudit) []*OrderProposalWindow {
	out := []*OrderProposalWindow{}
	for _, item := range items {
		derived := NewOrderProposalWindow(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanOrderProposalWindow(item *OrderProposalWindow) string {
	return demandtier.StrictDemandAuditBucket(item.WeightedExposure())
}
