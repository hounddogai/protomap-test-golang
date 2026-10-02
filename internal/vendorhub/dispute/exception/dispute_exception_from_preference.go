package exception

import (
	chargebackpreference "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/preference"
)

func SummarizeChargebackPreferencesForException(items []*chargebackpreference.ChargebackPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveDisputeExceptionsFromPreference(items []*chargebackpreference.ChargebackPreference) []*DisputeException {
	out := []*DisputeException{}
	for _, item := range items {
		derived := NewDisputeException(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeDisputeException(item *DisputeException) string {
	return chargebackpreference.ClassifyChargebackPreference(item.MeasuredValue())
}
