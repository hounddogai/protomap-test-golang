package digest

import (
	curbsideestimate "github.com/hounddogai/protomap-test-golang/internal/omnichannel/curbside/estimate"
)

func SummarizeCurbsideLedgersForAllocation(items []*curbsideestimate.CurbsideLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedExposure()
	}
	return totals
}

func DeriveHandoffAllocationsFromLedger(items []*curbsideestimate.CurbsideLedger) []*HandoffAllocation {
	out := []*HandoffAllocation{}
	for _, item := range items {
		derived := NewHandoffAllocation(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankHandoffAllocation(item *HandoffAllocation) string {
	return curbsideestimate.CurbsideLedgerBucket(item.MeasuredValue())
}
