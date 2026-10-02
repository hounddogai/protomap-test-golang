package lookbookcheckpoint

import (
	outreachprofile "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/profile"
)

func SummarizeOutreachSegmentsForClaim(items []*outreachprofile.OutreachSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedVolume()
	}
	return totals
}

func DeriveLookbookClaimsFromSegment(items []*outreachprofile.OutreachSegment) []*LookbookClaim {
	out := []*LookbookClaim{}
	for _, item := range items {
		derived := NewLookbookClaim(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func PlanLookbookClaim(item *LookbookClaim) string {
	return outreachprofile.NormalizeOutreachBundleCode(item.Code)
}
