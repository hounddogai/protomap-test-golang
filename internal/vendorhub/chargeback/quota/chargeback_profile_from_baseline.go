package quota

import (
	scorecardbaseline "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/baseline"
)

func SummarizeSeasonalScorecardBaselinesForProfile(items []*scorecardbaseline.SeasonalScorecardBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveChargebackProfilesFromBaseline(items []*scorecardbaseline.SeasonalScorecardBaseline) []*ChargebackProfile {
	out := []*ChargebackProfile{}
	for _, item := range items {
		derived := NewChargebackProfile(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanChargebackProfile(item *ChargebackProfile) float64 {
	return scorecardbaseline.ScorecardRollupWeight(8, true)
}
