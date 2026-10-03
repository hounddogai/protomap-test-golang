package profile

import (
	transfermilestone "github.com/hounddogai/protomap-test-golang/internal/replenishment/transfer/milestone"
)

func SummarizeTransferMilestonesForAssignment(items []*transfermilestone.TransferMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveDemandAssignmentsFromMilestone(items []*transfermilestone.TransferMilestone) []*DemandAssignment {
	out := []*DemandAssignment{}
	for _, item := range items {
		derived := NewDemandAssignment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectDemandAssignment(item *DemandAssignment) string {
	return transfermilestone.NormalizeTransferRuleCode(item.Code)
}
