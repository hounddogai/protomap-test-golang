package summary

import (
	journalagreement "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/agreement"
)

func SummarizeJournalAgreementsForSummary(items []*journalagreement.JournalAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveRemittanceSummariesFromAgreement(items []*journalagreement.JournalAgreement) []*RemittanceSummary {
	out := []*RemittanceSummary{}
	for _, item := range items {
		derived := NewRemittanceSummary(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func NormalizeRemittanceSummary(item *RemittanceSummary) string {
	return journalagreement.JournalAgreementBucket(item.MeasuredValue())
}
