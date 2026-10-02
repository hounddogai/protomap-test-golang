package preference

import (
	funnelagreement "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/agreement"
)

func SummarizeFunnelPoliciesForBaseline(items []*funnelagreement.FunnelPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveBasketBaselinesFromPolicy(items []*funnelagreement.FunnelPolicy) []*BasketBaseline {
	out := []*BasketBaseline{}
	for _, item := range items {
		derived := NewBasketBaseline(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileBasketBaseline(item *BasketBaseline) string {
	return funnelagreement.NormalizeTieredFunnelLedgerCode(item.Code)
}
