package variance

import (
	stylistcycle "github.com/hounddogai/protomap-test-golang/internal/clienteling/stylist/cycle"
)

func SummarizeRegionalStylistGroupsForGroup(items []*stylistcycle.RegionalStylistGroup) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetVolume()
	}
	return totals
}

func DeriveAppointmentGroupsFromGroup(items []*stylistcycle.RegionalStylistGroup) []*AppointmentGroup {
	out := []*AppointmentGroup{}
	for _, item := range items {
		derived := NewAppointmentGroup(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func ResolveAppointmentGroup(item *AppointmentGroup) string {
	return stylistcycle.ClassifyRegionalStylistGroup(item.MeasuredValue())
}
