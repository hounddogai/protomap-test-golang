package preference

import (
	markdownbatchedmarkdownwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/batchedmarkdownwindow"
)

func SummarizeRegionalMarkdownWindowsForPreference(items []*markdownbatchedmarkdownwindow.RegionalMarkdownWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveShrinkPreferencesFromWindow(items []*markdownbatchedmarkdownwindow.RegionalMarkdownWindow) []*ShrinkPreference {
	out := []*ShrinkPreference{}
	for _, item := range items {
		derived := NewShrinkPreference(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyShrinkPreferenceExtra(item *ShrinkPreference) string {
	return markdownbatchedmarkdownwindow.MarkdownRollupBucket(item.MeasuredValue())
}
