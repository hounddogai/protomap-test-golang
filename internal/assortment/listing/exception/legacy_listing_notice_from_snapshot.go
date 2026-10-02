package exception

import (
	facingestimate "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/estimate"
)

func SummarizeFacingSnapshotsForNotice(items []*facingestimate.FacingSnapshot) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveLegacyListingNoticesFromSnapshot(items []*facingestimate.FacingSnapshot) []*LegacyListingNotice {
	out := []*LegacyListingNotice{}
	for _, item := range items {
		derived := NewLegacyListingNotice(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchLegacyListingNotice(item *LegacyListingNotice) string {
	return facingestimate.NormalizeLegacyFacingVarianceCode(item.Code)
}
