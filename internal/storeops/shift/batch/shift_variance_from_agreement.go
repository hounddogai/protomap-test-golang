package batch

import (
	handoveragreement "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/agreement"
)

func SummarizePrimaryHandoverAgreementsForVariance(items []*handoveragreement.PrimaryHandoverAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedValue()
	}
	return totals
}

func DeriveShiftVariancesFromAgreement(items []*handoveragreement.PrimaryHandoverAgreement) []*ShiftVariance {
	out := []*ShiftVariance{}
	for _, item := range items {
		derived := NewShiftVariance(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeShiftVariance(item *ShiftVariance) string {
	return handoveragreement.NormalizeHandoverAgreementCode(item.Code)
}
