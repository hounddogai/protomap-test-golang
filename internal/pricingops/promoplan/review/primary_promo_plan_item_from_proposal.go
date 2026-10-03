package review

import (
	pricezoneclaim "github.com/hounddogai/protomap-test-golang/internal/pricingops/pricezone/claim"
)

func SummarizePriceZoneProposalsForItem(items []*pricezoneclaim.PriceZoneProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DerivePrimaryPromoPlanItemsFromProposal(items []*pricezoneclaim.PriceZoneProposal) []*PrimaryPromoPlanItem {
	out := []*PrimaryPromoPlanItem{}
	for _, item := range items {
		derived := NewPrimaryPromoPlanItem(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScorePrimaryPromoPlanItem(item *PrimaryPromoPlanItem) string {
	return pricezoneclaim.PriceZoneSnapshotBucket(item.AdjustedTotal())
}
