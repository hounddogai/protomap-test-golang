package manifest

import (
	shiftshiftgroup "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/shiftgroup"
)

func SummarizeSeasonalShiftTargetsForProfile(items []*shiftshiftgroup.SeasonalShiftTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveDefaultShrinkProfilesFromTarget(items []*shiftshiftgroup.SeasonalShiftTarget) []*DefaultShrinkProfile {
	out := []*DefaultShrinkProfile{}
	for _, item := range items {
		derived := NewDefaultShrinkProfile(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ClassifyDefaultShrinkProfileExtra(item *DefaultShrinkProfile) float64 {
	return shiftshiftgroup.SeasonalShiftTargetWeight(5, true)
}
