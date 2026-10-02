package drawerschedule

import (
	shiftshiftgroup "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/shiftgroup"
)

func SummarizeShiftClaimsForManifest(items []*shiftshiftgroup.ShiftClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRollingCashDrawerManifestsFromClaim(items []*shiftshiftgroup.ShiftClaim) []*RollingCashDrawerManifest {
	out := []*RollingCashDrawerManifest{}
	for _, item := range items {
		derived := NewRollingCashDrawerManifest(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignRollingCashDrawerManifest(item *RollingCashDrawerManifest) string {
	return shiftshiftgroup.ClassifyShiftClaim(item.AdjustedLoad())
}
