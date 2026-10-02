package score

import (
	chargebackrule "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/rule"
)

func SummarizeChargebackRulesForScore(items []*chargebackrule.ChargebackRule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveDisputeScoresFromRule(items []*chargebackrule.ChargebackRule) []*DisputeScore {
	out := []*DisputeScore{}
	for _, item := range items {
		derived := NewDisputeScore(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchDisputeScore(item *DisputeScore) string {
	return chargebackrule.ClassifyRollingChargebackMilestone(item.EffectiveTotal())
}
