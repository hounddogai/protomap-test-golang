package cycle

import (
	outreachoutreachdigest "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/outreachdigest"
)

func SummarizeGlobalOutreachDigestsForThreshold(items []*outreachoutreachdigest.GlobalOutreachDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveStylistThresholdsFromDigest(items []*outreachoutreachdigest.GlobalOutreachDigest) []*StylistThreshold {
	out := []*StylistThreshold{}
	for _, item := range items {
		derived := NewStylistThreshold(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleStylistThreshold(item *StylistThreshold) string {
	return outreachoutreachdigest.GlobalOutreachDigestBucket(item.NetTotal())
}
