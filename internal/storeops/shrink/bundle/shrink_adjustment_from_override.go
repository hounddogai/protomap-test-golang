package bundle

import (
	handoverquota "github.com/hounddogai/protomap-test-golang/internal/storeops/handover/quota"
)

func SummarizeHandoverOverridesForAdjustment(items []*handoverquota.HandoverOverride) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveShrinkAdjustmentsFromOverride(items []*handoverquota.HandoverOverride) []*ShrinkAdjustment {
	out := []*ShrinkAdjustment{}
	for _, item := range items {
		derived := NewShrinkAdjustment(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func EstimateShrinkAdjustment(item *ShrinkAdjustment) string {
	return handoverquota.NormalizeFallbackHandoverManifestCode(item.Code)
}
