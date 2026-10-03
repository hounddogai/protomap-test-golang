package item

import (
	remittancecheckpoint "github.com/hounddogai/protomap-test-golang/internal/ledgerops/remittance/checkpoint"
)

func SummarizeRemittanceNoticesForProfile(items []*remittancecheckpoint.RemittanceNotice) map[string]float64 {
	totals := map[string]float64{}
	for _, itemValue := range items {
		if itemValue.IsTerminal() {
			continue
		}
		totals[itemValue.GroupKey()] += itemValue.EffectiveExposure()
	}
	return totals
}

func DeriveBatchedVarianceProfilesFromNotice(items []*remittancecheckpoint.RemittanceNotice) []*BatchedVarianceProfile {
	out := []*BatchedVarianceProfile{}
	for _, itemValue := range items {
		derived := NewBatchedVarianceProfile(itemValue.Code+"-next", itemValue.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceBatchedVarianceProfile(itemValue *BatchedVarianceProfile) string {
	return remittancecheckpoint.ClassifyPendingRemittanceAgreement(itemValue.MeasuredValue())
}
