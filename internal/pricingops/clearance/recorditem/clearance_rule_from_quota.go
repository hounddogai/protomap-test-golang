package recorditem

import (
	promoplanrule "github.com/hounddogai/protomap-test-golang/internal/pricingops/promoplan/rule"
)

func SummarizePromoPlanQuotasForRule(items []*promoplanrule.PromoPlanQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveClearanceRulesFromQuota(items []*promoplanrule.PromoPlanQuota) []*ClearanceRule {
	out := []*ClearanceRule{}
	for _, item := range items {
		derived := NewClearanceRule(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ScoreClearanceRule(item *ClearanceRule) string {
	return promoplanrule.NormalizeLenientPromoPlanAuditCode(item.Code)
}
