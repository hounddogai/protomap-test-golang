package digest

import (
	shiftthreshold "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/threshold"
)

func SummarizeShiftThresholdsForDigest(items []*shiftthreshold.ShiftThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveLegacyTaskDigestsFromThreshold(items []*shiftthreshold.ShiftThreshold) []*LegacyTaskDigest {
	out := []*LegacyTaskDigest{}
	for _, item := range items {
		derived := NewLegacyTaskDigest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchLegacyTaskDigest(item *LegacyTaskDigest) string {
	return shiftthreshold.NormalizeShiftMetricCode(item.Code)
}
