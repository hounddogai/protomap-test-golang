package segment

import (
	delistingdigest "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/digest"
)

func SummarizeDelistingDigestsForTemplate(items []*delistingdigest.DelistingDigest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedTotal()
	}
	return totals
}

func DeriveRegionalLocalizationTemplatesFromDigest(items []*delistingdigest.DelistingDigest) []*RegionalLocalizationTemplate {
	out := []*RegionalLocalizationTemplate{}
	for _, item := range items {
		derived := NewRegionalLocalizationTemplate(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankRegionalLocalizationTemplate(item *RegionalLocalizationTemplate) string {
	return delistingdigest.DelistingDigestBucket(item.AdjustedVolume())
}
