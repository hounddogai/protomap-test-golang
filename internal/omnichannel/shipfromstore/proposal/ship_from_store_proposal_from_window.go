package proposal

import (
	clickreserverule "github.com/hounddogai/protomap-test-golang/internal/omnichannel/clickreserve/rule"
)

func SummarizeClickReserveWindowsForProposal(items []*clickreserverule.ClickReserveWindow) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveShipFromStoreProposalsFromWindow(items []*clickreserverule.ClickReserveWindow) []*ShipFromStoreProposal {
	out := []*ShipFromStoreProposal{}
	for _, item := range items {
		derived := NewShipFromStoreProposal(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchShipFromStoreProposal(item *ShipFromStoreProposal) string {
	return clickreserverule.NormalizeClickReserveRuleCode(item.Code)
}
