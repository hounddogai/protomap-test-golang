package tier

import (
	scorecardgroup "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/group"
)

func SummarizeTieredScorecardGroupsForTier(items []*scorecardgroup.TieredScorecardGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveScorecardTiersFromGroup(items []*scorecardgroup.TieredScorecardGroup) []*ScorecardTier {
	out := []*ScorecardTier{}
	for _, item := range items {
		derived := NewScorecardTier(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleScorecardTier(item *ScorecardTier) string {
	return scorecardgroup.ClassifyScorecardWindow(item.NetValue())
}
