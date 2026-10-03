package score

import (
	catalogfeedexception "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/exception"
)

func SummarizeManualCatalogFeedCheckpointsForMilestone(items []*catalogfeedexception.ManualCatalogFeedCheckpoint) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveRegionalDisputeMilestonesFromCheckpoint(items []*catalogfeedexception.ManualCatalogFeedCheckpoint) []*RegionalDisputeMilestone {
	out := []*RegionalDisputeMilestone{}
	for _, item := range items {
		derived := NewRegionalDisputeMilestone(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ApplyRegionalDisputeMilestone(item *RegionalDisputeMilestone) float64 {
	return catalogfeedexception.CatalogFeedReservationWeight(6, true)
}
