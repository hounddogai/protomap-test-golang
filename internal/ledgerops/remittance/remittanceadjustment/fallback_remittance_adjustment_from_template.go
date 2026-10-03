package remittanceadjustment

import (
	reconciliationtemplate "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/template"
)

func SummarizeReconciliationTemplatesForAdjustment(items []*reconciliationtemplate.ReconciliationTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveFallbackRemittanceAdjustmentsFromTemplate(items []*reconciliationtemplate.ReconciliationTemplate) []*FallbackRemittanceAdjustment {
	out := []*FallbackRemittanceAdjustment{}
	for _, item := range items {
		derived := NewFallbackRemittanceAdjustment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeFallbackRemittanceAdjustment(item *FallbackRemittanceAdjustment) string {
	return reconciliationtemplate.ReconciliationTemplateBucket(item.ProjectedValue())
}
