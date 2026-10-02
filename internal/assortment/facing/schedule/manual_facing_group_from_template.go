package schedule

import (
	facingagreement "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/agreement"
)

func SummarizePrimaryFacingTemplatesForGroup(items []*facingagreement.PrimaryFacingTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveManualFacingGroupsFromTemplate(items []*facingagreement.PrimaryFacingTemplate) []*ManualFacingGroup {
	out := []*ManualFacingGroup{}
	for _, item := range items {
		derived := NewManualFacingGroup(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func PlanManualFacingGroup(item *ManualFacingGroup) float64 {
	return facingagreement.PrimaryFacingTemplateWeight(5, true)
}
