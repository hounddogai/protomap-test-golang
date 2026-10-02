package estimate

import (
	shipfromstoreplan "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/plan"
)

func SummarizeShipFromStorePlansForClaim(items []*shipfromstoreplan.ShipFromStorePlan) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.AdjustedLoad()
	}
	return totals
}

func DeriveStrictClickReserveClaimsFromPlan(items []*shipfromstoreplan.ShipFromStorePlan) []*StrictClickReserveClaim {
	out := []*StrictClickReserveClaim{}
	for _, item := range items {
		derived := NewStrictClickReserveClaim(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SummarizeStrictClickReserveClaim(item *StrictClickReserveClaim) string {
	return shipfromstoreplan.LenientShipFromStoreTemplateBucket(item.ProjectedTotal())
}
