package profile

import (
	curbsidescore "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/score"
)

func SummarizeStrictCurbsideTargetsForException(items []*curbsidescore.StrictCurbsideTarget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveCurbsideExceptionsFromTarget(items []*curbsidescore.StrictCurbsideTarget) []*CurbsideException {
	out := []*CurbsideException{}
	for _, item := range items {
		derived := NewCurbsideException(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateCurbsideException(item *CurbsideException) string {
	return curbsidescore.ClassifyCurbsideScore(item.MeasuredValue())
}
