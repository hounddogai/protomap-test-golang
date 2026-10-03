package exception

import (
	settlementagreement "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/agreement"
)

func SummarizeCappedSettlementAgreementsForRule(items []*settlementagreement.CappedSettlementAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveAccrualRulesFromAgreement(items []*settlementagreement.CappedSettlementAgreement) []*AccrualRule {
	out := []*AccrualRule{}
	for _, item := range items {
		derived := NewAccrualRule(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func AssignAccrualRule(item *AccrualRule) float64 {
	return settlementagreement.SettlementOverrideWeight(2, true)
}
