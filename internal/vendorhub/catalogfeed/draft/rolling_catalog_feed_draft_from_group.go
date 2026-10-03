package draft

import (
	scorecardgroup "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/group"
)

func SummarizeTieredScorecardGroupsForDraft(items []*scorecardgroup.TieredScorecardGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRollingCatalogFeedDraftsFromGroup(items []*scorecardgroup.TieredScorecardGroup) []*RollingCatalogFeedDraft {
	out := []*RollingCatalogFeedDraft{}
	for _, item := range items {
		derived := NewRollingCatalogFeedDraft(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanRollingCatalogFeedDraft(item *RollingCatalogFeedDraft) string {
	return scorecardgroup.ClassifyScorecardWindow(item.WeightedValue())
}
