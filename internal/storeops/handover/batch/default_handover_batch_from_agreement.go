package batch

import (
	taskagreement "github.com/hounddogai/protomap-test-golang/internal/storeops/task/agreement"
)

func SummarizeAdaptiveTaskAgreementsForBatch(items []*taskagreement.AdaptiveTaskAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveVolume()
	}
	return totals
}

func DeriveDefaultHandoverBatchesFromAgreement(items []*taskagreement.AdaptiveTaskAgreement) []*DefaultHandoverBatch {
	out := []*DefaultHandoverBatch{}
	for _, item := range items {
		derived := NewDefaultHandoverBatch(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchDefaultHandoverBatch(item *DefaultHandoverBatch) float64 {
	return taskagreement.AdaptiveTaskAgreementWeight(1, true)
}
