package profile

import (
	lookbookreservation "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/reservation"
)

func SummarizeLookbookReservationsForThreshold(items []*lookbookreservation.LookbookReservation) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveDefaultLookbookThresholdsFromReservation(items []*lookbookreservation.LookbookReservation) []*DefaultLookbookThreshold {
	out := []*DefaultLookbookThreshold{}
	for _, item := range items {
		derived := NewDefaultLookbookThreshold(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func DeriveDefaultLookbookThreshold(item *DefaultLookbookThreshold) string {
	return lookbookreservation.LookbookReservationBucket(item.ProjectedTotal())
}
