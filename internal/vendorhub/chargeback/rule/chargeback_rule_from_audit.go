package rule

import (
	scorecardestimate "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/estimate"
)

func SummarizeScorecardAuditsForRule(items []*scorecardestimate.ScorecardAudit) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveChargebackRulesFromAudit(items []*scorecardestimate.ScorecardAudit) []*ChargebackRule {
	out := []*ChargebackRule{}
	for _, item := range items {
		derived := NewChargebackRule(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeChargebackRule(item *ChargebackRule) string {
	return scorecardestimate.BatchedScorecardBundleBucket(item.WeightedVolume())
}
