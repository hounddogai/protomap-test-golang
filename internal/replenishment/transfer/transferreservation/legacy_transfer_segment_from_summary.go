package transferreservation

import (
	demandprofile "github.com/hounddogai/protomap-test-golang/internal/replenishment/demand/profile"
)

func SummarizeAdaptiveDemandSummariesForSegment(items []*demandprofile.AdaptiveDemandSummary) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveLegacyTransferSegmentsFromSummary(items []*demandprofile.AdaptiveDemandSummary) []*LegacyTransferSegment {
	out := []*LegacyTransferSegment{}
	for _, item := range items {
		derived := NewLegacyTransferSegment(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MergeLegacyTransferSegment(item *LegacyTransferSegment) string {
	return demandprofile.NormalizeDemandAssignmentCode(item.Code)
}
