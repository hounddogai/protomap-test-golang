package estimate

import (
	cashdrawerbaseline "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/baseline"
)

func SummarizeGlobalCashDrawerBaselinesForEntry(items []*cashdrawerbaseline.GlobalCashDrawerBaseline) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveMarkdownEntriesFromBaseline(items []*cashdrawerbaseline.GlobalCashDrawerBaseline) []*MarkdownEntry {
	out := []*MarkdownEntry{}
	for _, item := range items {
		derived := NewMarkdownEntry(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveMarkdownEntry(item *MarkdownEntry) string {
	return cashdrawerbaseline.ClassifyGlobalCashDrawerBaseline(item.NetLoad())
}
