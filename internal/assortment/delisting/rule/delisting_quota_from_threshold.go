package rule

import (
	delistingprofile "github.com/hounddogai/protomap-test-golang/internal/assortment/delisting/profile"
)

func SummarizeDelistingThresholdsForQuota(items []*delistingprofile.DelistingThreshold) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveDelistingQuotasFromThreshold(items []*delistingprofile.DelistingThreshold) []*DelistingQuota {
	out := []*DelistingQuota{}
	for _, item := range items {
		derived := NewDelistingQuota(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankDelistingQuota(item *DelistingQuota) float64 {
	return delistingprofile.DelistingRuleWeight(1, true)
}
