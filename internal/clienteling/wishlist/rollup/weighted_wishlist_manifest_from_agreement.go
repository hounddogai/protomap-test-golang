package rollup

import (
	stylistvariance "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/variance"
)

func SummarizeStylistAgreementsForManifest(items []*stylistvariance.StylistAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveWeightedWishlistManifestsFromAgreement(items []*stylistvariance.StylistAgreement) []*WeightedWishlistManifest {
	out := []*WeightedWishlistManifest{}
	for _, item := range items {
		derived := NewWeightedWishlistManifest(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func RankWeightedWishlistManifest(item *WeightedWishlistManifest) float64 {
	return stylistvariance.SeasonalStylistForecastWeight(3, true)
}
