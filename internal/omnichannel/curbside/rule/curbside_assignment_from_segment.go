package rule

import (
	clickreservereserverule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/reserverule"
)

func SummarizeSeasonalClickReserveSegmentsForAssignment(items []*clickreservereserverule.SeasonalClickReserveSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedValue()
	}
	return totals
}

func DeriveCurbsideAssignmentsFromSegment(items []*clickreservereserverule.SeasonalClickReserveSegment) []*CurbsideAssignment {
	out := []*CurbsideAssignment{}
	for _, item := range items {
		derived := NewCurbsideAssignment(item.Code+"-draft", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func DeriveCurbsideAssignment(item *CurbsideAssignment) float64 {
	return clickreservereserverule.ClickReserveBundleWeight(6, true)
}
