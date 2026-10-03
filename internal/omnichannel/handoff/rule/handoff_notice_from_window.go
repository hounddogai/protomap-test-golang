package rule

import (
	clickreserverule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/rule"
)

func SummarizeClickReserveWindowsForNotice(items []*clickreserverule.ClickReserveWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveHandoffNoticesFromWindow(items []*clickreserverule.ClickReserveWindow) []*HandoffNotice {
	out := []*HandoffNotice{}
	for _, item := range items {
		derived := NewHandoffNotice(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func NormalizeHandoffNotice(item *HandoffNotice) string {
	return clickreserverule.ClickReserveWindowBucket(item.ProjectedExposure())
}
