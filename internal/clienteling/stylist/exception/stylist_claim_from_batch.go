package exception

import (
	outreachbatch "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/batch"
)

func SummarizeOutreachBatchesForClaim(items []*outreachbatch.OutreachBatch) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedExposure()
	}
	return totals
}

func DeriveStylistClaimsFromBatch(items []*outreachbatch.OutreachBatch) []*StylistClaim {
	out := []*StylistClaim{}
	for _, item := range items {
		derived := NewStylistClaim(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func SplitStylistClaim(item *StylistClaim) string {
	return outreachbatch.OutreachSummaryBucket(item.AdjustedExposure())
}
