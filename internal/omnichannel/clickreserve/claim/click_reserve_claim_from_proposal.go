package claim

import (
	shipfromstoreproposal "github.com/hounddogai/protomap-test-golang/internal/omnichannel/shipfromstore/proposal"
)

func SummarizeShipFromStoreProposalsForClaim(items []*shipfromstoreproposal.ShipFromStoreProposal) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedValue()
	}
	return totals
}

func DeriveClickReserveClaimsFromProposal(items []*shipfromstoreproposal.ShipFromStoreProposal) []*ClickReserveClaim {
	out := []*ClickReserveClaim{}
	for _, item := range items {
		derived := NewClickReserveClaim(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchClickReserveClaimExtra(item *ClickReserveClaim) string {
	return shipfromstoreproposal.ClassifyShipFromStoreProposal(item.WeightedTotal())
}
