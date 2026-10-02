package template

import (
	journalagreement "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/agreement"
)

func SummarizeJournalAgreementsForPreference(items []*journalagreement.JournalAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveReconciliationPreferencesFromAgreement(items []*journalagreement.JournalAgreement) []*ReconciliationPreference {
	out := []*ReconciliationPreference{}
	for _, item := range items {
		derived := NewReconciliationPreference(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignReconciliationPreference(item *ReconciliationPreference) string {
	return journalagreement.JournalAgreementBucket(item.MeasuredValue())
}
