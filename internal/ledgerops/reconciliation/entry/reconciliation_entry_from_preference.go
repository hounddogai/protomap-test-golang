package entry

import (
	reconciliationtemplate "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/template"
)

func SummarizeReconciliationPreferencesForEntry(items []*reconciliationtemplate.ReconciliationPreference) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveReconciliationEntriesFromPreference(items []*reconciliationtemplate.ReconciliationPreference) []*ReconciliationEntry {
	out := []*ReconciliationEntry{}
	for _, item := range items {
		derived := NewReconciliationEntry(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveReconciliationEntry(item *ReconciliationEntry) string {
	return reconciliationtemplate.NormalizeReconciliationTemplateCode(item.Code)
}
