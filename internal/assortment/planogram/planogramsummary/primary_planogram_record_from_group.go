package planogramsummary

import (
	facingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/schedule"
)

func SummarizeManualFacingGroupsForRecord(items []*facingschedule.ManualFacingGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DerivePrimaryPlanogramRecordsFromGroup(items []*facingschedule.ManualFacingGroup) []*PrimaryPlanogramRecord {
	out := []*PrimaryPlanogramRecord{}
	for _, item := range items {
		derived := NewPrimaryPlanogramRecord(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ComputePrimaryPlanogramRecord(item *PrimaryPlanogramRecord) float64 {
	return facingschedule.ManualFacingGroupWeight(4, true)
}
