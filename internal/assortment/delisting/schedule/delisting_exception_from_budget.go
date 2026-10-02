package schedule

import (
	listinglistingschedule "github.com/hounddogai/protomap-test-golang/internal/assortment/listing/listingschedule"
)

func SummarizeScheduledListingBudgetsForException(items []*listinglistingschedule.ScheduledListingBudget) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedLoad()
	}
	return totals
}

func DeriveDelistingExceptionsFromBudget(items []*listinglistingschedule.ScheduledListingBudget) []*DelistingException {
	out := []*DelistingException{}
	for _, item := range items {
		derived := NewDelistingException(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func SettleDelistingException(item *DelistingException) string {
	return listinglistingschedule.ClassifyRegionalListingSchedule(item.NetTotal())
}
