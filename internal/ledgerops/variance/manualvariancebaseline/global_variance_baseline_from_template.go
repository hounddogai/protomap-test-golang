package manualvariancebaseline

import (
	journaljournalgroup "github.com/hounddogai/protomap-test-golang/internal/ledgerops/journal/journalgroup"
)

func SummarizeJournalTemplatesForBaseline(items []*journaljournalgroup.JournalTemplate) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveGlobalVarianceBaselinesFromTemplate(items []*journaljournalgroup.JournalTemplate) []*GlobalVarianceBaseline {
	out := []*GlobalVarianceBaseline{}
	for _, item := range items {
		derived := NewGlobalVarianceBaseline(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}
