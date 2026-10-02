package rollup

import (
	shiftwindow "github.com/hounddogai/protomap-test-golang/internal/storeops/shift/window"
)

func SummarizeShiftDigestsForPreference(items []*shiftwindow.ShiftDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveHandoverPreferencesFromDigest(items []*shiftwindow.ShiftDigest) []*HandoverPreference {
	out := []*HandoverPreference{}
	for _, item := range items {
		derived := NewHandoverPreference(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchHandoverPreference(item *HandoverPreference) string {
	return shiftwindow.ShiftDigestBucket(item.NetExposure())
}
