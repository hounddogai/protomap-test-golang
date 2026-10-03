package batch

import (
	markdownmanifest "github.com/hounddogai/protomap-test-golang/internal/storeops/markdown/manifest"
)

func SummarizeMarkdownManifestsForManifest(items []*markdownmanifest.MarkdownManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveDefaultShiftManifestsFromManifest(items []*markdownmanifest.MarkdownManifest) []*DefaultShiftManifest {
	out := []*DefaultShiftManifest{}
	for _, item := range items {
		derived := NewDefaultShiftManifest(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ProjectDefaultShiftManifest(item *DefaultShiftManifest) string {
	return markdownmanifest.MarkdownManifestBucket(item.EffectiveValue())
}
