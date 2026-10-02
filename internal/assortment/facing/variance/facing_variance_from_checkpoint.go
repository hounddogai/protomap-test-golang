package variance

import (
	localizationcheckpoint "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/checkpoint"
)

func SummarizeLocalizationCheckpointsForVariance(items []*localizationcheckpoint.LocalizationCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveFacingVariancesFromCheckpoint(items []*localizationcheckpoint.LocalizationCheckpoint) []*FacingVariance {
	out := []*FacingVariance{}
	for _, item := range items {
		derived := NewFacingVariance(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleFacingVariance(item *FacingVariance) string {
	return localizationcheckpoint.ClassifyLocalizationCheckpoint(item.EffectiveLoad())
}
