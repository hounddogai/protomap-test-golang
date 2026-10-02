package feedprofile

import (
	scorecardrecorditem "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/recorditem"
)

func SummarizeScorecardCheckpointsForMilestone(items []*scorecardrecorditem.ScorecardCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveCappedCatalogFeedMilestonesFromCheckpoint(items []*scorecardrecorditem.ScorecardCheckpoint) []*CappedCatalogFeedMilestone {
	out := []*CappedCatalogFeedMilestone{}
	for _, item := range items {
		derived := NewCappedCatalogFeedMilestone(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeCappedCatalogFeedMilestone(item *CappedCatalogFeedMilestone) float64 {
	return scorecardrecorditem.ScorecardSegmentWeight(1, true)
}
