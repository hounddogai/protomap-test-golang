package listingdraft

import (
	facingledger "github.com/hounddogai/protomap-test-golang/internal/assortment/facing/ledger"
)

func SummarizeFacingReservationsForDraft(items []*facingledger.FacingReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DerivePrimaryListingDraftsFromReservation(items []*facingledger.FacingReservation) []*PrimaryListingDraft {
	out := []*PrimaryListingDraft{}
	for _, item := range items {
		derived := NewPrimaryListingDraft(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func DerivePrimaryListingDraft(item *PrimaryListingDraft) string {
	return facingledger.NormalizeFacingReservationCode(item.Code)
}
