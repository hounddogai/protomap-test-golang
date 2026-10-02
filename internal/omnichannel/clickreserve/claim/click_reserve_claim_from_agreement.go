package claim

import (
	handoffrule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/handoff/rule"
)

func SummarizeHandoffAgreementsForClaim(items []*handoffrule.HandoffAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveClickReserveClaimsFromAgreement(items []*handoffrule.HandoffAgreement) []*ClickReserveClaim {
	out := []*ClickReserveClaim{}
	for _, item := range items {
		derived := NewClickReserveClaim(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchClickReserveClaim(item *ClickReserveClaim) float64 {
	return handoffrule.HandoffExceptionWeight(6, true)
}
