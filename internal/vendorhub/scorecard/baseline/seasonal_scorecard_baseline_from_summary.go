package baseline

import (
	scorecardsummary "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/summary"
)

func SummarizeScorecardSummariesForBaseline(items []*scorecardsummary.ScorecardSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveSeasonalScorecardBaselinesFromSummary(items []*scorecardsummary.ScorecardSummary) []*SeasonalScorecardBaseline {
	out := []*SeasonalScorecardBaseline{}
	for _, item := range items {
		derived := NewSeasonalScorecardBaseline(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankSeasonalScorecardBaseline(item *SeasonalScorecardBaseline) string {
	return scorecardsummary.ClassifyScorecardMapping(item.MeasuredValue())
}
