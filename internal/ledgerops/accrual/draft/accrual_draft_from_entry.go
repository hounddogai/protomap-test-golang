package draft

import (
	settlementrequest "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/request"
)

func SummarizeSettlementEntriesForDraft(items []*settlementrequest.SettlementEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveAccrualDraftsFromEntry(items []*settlementrequest.SettlementEntry) []*AccrualDraft {
	out := []*AccrualDraft{}
	for _, item := range items {
		derived := NewAccrualDraft(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AssignAccrualDraft(item *AccrualDraft) float64 {
	return settlementrequest.SettlementEntryWeight(7, true)
}
