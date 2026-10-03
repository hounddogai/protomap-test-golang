package mapping

import (
	settlementvariance "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/variance"
)

func SummarizeSettlementVariancesForDraft(items []*settlementvariance.SettlementVariance) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveManualRemittanceDraftsFromVariance(items []*settlementvariance.SettlementVariance) []*ManualRemittanceDraft {
	out := []*ManualRemittanceDraft{}
	for _, item := range items {
		derived := NewManualRemittanceDraft(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyManualRemittanceDraft(item *ManualRemittanceDraft) float64 {
	return settlementvariance.SettlementAgreementWeight(1, true)
}
