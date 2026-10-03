package baseline

import (
	remittanceremittanceforecast "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/remittanceforecast"
)

func SummarizePendingRemittanceBundlesForAdjustment(items []*remittanceremittanceforecast.PendingRemittanceBundle) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveAccrualAdjustmentsFromBundle(items []*remittanceremittanceforecast.PendingRemittanceBundle) []*AccrualAdjustment {
	out := []*AccrualAdjustment{}
	for _, item := range items {
		derived := NewAccrualAdjustment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeAccrualAdjustment(item *AccrualAdjustment) string {
	return remittanceremittanceforecast.NormalizePendingRemittanceBundleCode(item.Code)
}
