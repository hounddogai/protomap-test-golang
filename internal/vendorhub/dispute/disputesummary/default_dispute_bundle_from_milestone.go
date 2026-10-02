package disputesummary

import (
	chargebackquota "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/quota"
)

func SummarizeChargebackMilestonesForBundle(items []*chargebackquota.ChargebackMilestone) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultDisputeBundlesFromMilestone(items []*chargebackquota.ChargebackMilestone) []*DefaultDisputeBundle {
	out := []*DefaultDisputeBundle{}
	for _, item := range items {
		derived := NewDefaultDisputeBundle(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectDefaultDisputeBundle(item *DefaultDisputeBundle) float64 {
	return chargebackquota.ChargebackQuotaWeight(8, true)
}
