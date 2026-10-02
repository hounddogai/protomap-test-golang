package budget

import (
	varianceplan "github.com/hounddogai/protomap-test-golang/internal/ledgerops/variance/plan"
)

func SummarizeVarianceAgreementsForAssignment(items []*varianceplan.VarianceAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedExposure()
	}
	return totals
}

func DeriveReconciliationAssignmentsFromAgreement(items []*varianceplan.VarianceAgreement) []*ReconciliationAssignment {
	out := []*ReconciliationAssignment{}
	for _, item := range items {
		derived := NewReconciliationAssignment(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchReconciliationAssignment(item *ReconciliationAssignment) string {
	return varianceplan.ClassifyVariancePlan(item.AdjustedVolume())
}
