package segment

import (
	reconciliationgroup "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/group"
)

func SummarizeReconciliationGroupsForMapping(items []*reconciliationgroup.ReconciliationGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DerivePrimaryVarianceMappingsFromGroup(items []*reconciliationgroup.ReconciliationGroup) []*PrimaryVarianceMapping {
	out := []*PrimaryVarianceMapping{}
	for _, item := range items {
		derived := NewPrimaryVarianceMapping(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettlePrimaryVarianceMapping(item *PrimaryVarianceMapping) string {
	return reconciliationgroup.ClassifyRegionalReconciliationAllocation(item.AdjustedVolume())
}
