package proposal

import (
	funnelentry "github.com/hounddogai/protomap-test-golang/internal/insights/funnel/entry"
)

func SummarizeFunnelEntriesForProposal(items []*funnelentry.FunnelEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.MeasuredValue()
	}
	return totals
}

func DeriveUpliftProposalsFromEntry(items []*funnelentry.FunnelEntry) []*UpliftProposal {
	out := []*UpliftProposal{}
	for _, item := range items {
		derived := NewUpliftProposal(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MatchUpliftProposal(item *UpliftProposal) float64 {
	return funnelentry.FunnelEntryWeight(5, true)
}
