package manifest

import (
	cashdrawerdrawerschedule "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/drawerschedule"
)

func SummarizeStrictCashDrawerSchedulesForManifest(items []*cashdrawerdrawerschedule.StrictCashDrawerSchedule) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveMarkdownManifestsFromSchedule(items []*cashdrawerdrawerschedule.StrictCashDrawerSchedule) []*MarkdownManifest {
	out := []*MarkdownManifest{}
	for _, item := range items {
		derived := NewMarkdownManifest(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeMarkdownManifest(item *MarkdownManifest) float64 {
	return cashdrawerdrawerschedule.CashDrawerRuleWeight(2, true)
}
