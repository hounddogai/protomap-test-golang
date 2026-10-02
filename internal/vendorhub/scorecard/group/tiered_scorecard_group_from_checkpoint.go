package group

import (
	scorecardrecorditem "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/recorditem"
)

func SummarizeScorecardCheckpointsForGroup(items []*scorecardrecorditem.ScorecardCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveTieredScorecardGroupsFromCheckpoint(items []*scorecardrecorditem.ScorecardCheckpoint) []*TieredScorecardGroup {
	out := []*TieredScorecardGroup{}
	for _, item := range items {
		derived := NewTieredScorecardGroup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeTieredScorecardGroup(item *TieredScorecardGroup) string {
	return scorecardrecorditem.NormalizeScorecardCheckpointCode(item.Code)
}
