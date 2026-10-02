package milestone

import (
	markdownmanifest "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/manifest"
)

func SummarizeMarkdownManifestsForMilestone(items []*markdownmanifest.MarkdownManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCashDrawerMilestonesFromManifest(items []*markdownmanifest.MarkdownManifest) []*CashDrawerMilestone {
	out := []*CashDrawerMilestone{}
	for _, item := range items {
		derived := NewCashDrawerMilestone(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeCashDrawerMilestone(item *CashDrawerMilestone) float64 {
	return markdownmanifest.MarkdownManifestWeight(7, true)
}
