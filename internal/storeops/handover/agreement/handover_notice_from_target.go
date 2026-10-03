package agreement

import (
	shiftshiftgroup "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/shiftgroup"
)

func SummarizeSeasonalShiftTargetsForNotice(items []*shiftshiftgroup.SeasonalShiftTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveHandoverNoticesFromTarget(items []*shiftshiftgroup.SeasonalShiftTarget) []*HandoverNotice {
	out := []*HandoverNotice{}
	for _, item := range items {
		derived := NewHandoverNotice(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ComputeHandoverNotice(item *HandoverNotice) float64 {
	return shiftshiftgroup.ShiftClaimWeight(4, true)
}
