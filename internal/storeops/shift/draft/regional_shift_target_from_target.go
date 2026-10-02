package draft

import (
	cashdrawerbundle "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/bundle"
)

func SummarizeLegacyCashDrawerTargetsForTarget(items []*cashdrawerbundle.LegacyCashDrawerTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveRegionalShiftTargetsFromTarget(items []*cashdrawerbundle.LegacyCashDrawerTarget) []*RegionalShiftTarget {
	out := []*RegionalShiftTarget{}
	for _, item := range items {
		derived := NewRegionalShiftTarget(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeRegionalShiftTarget(item *RegionalShiftTarget) string {
	return cashdrawerbundle.NormalizeRegionalCashDrawerBundleCode(item.Code)
}
