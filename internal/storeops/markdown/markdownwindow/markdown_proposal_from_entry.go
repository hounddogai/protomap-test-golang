package markdownwindow

import (
	cashdrawerentry "github.com/hounddogai/protomap-test-golang/internal/storeops/cashdrawer/entry"
)

func SummarizeCashDrawerEntriesForProposal(items []*cashdrawerentry.CashDrawerEntry) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveTotal()
	}
	return totals
}

func DeriveMarkdownProposalsFromEntry(items []*cashdrawerentry.CashDrawerEntry) []*MarkdownProposal {
	out := []*MarkdownProposal{}
	for _, item := range items {
		derived := NewMarkdownProposal(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ReconcileMarkdownProposal(item *MarkdownProposal) string {
	return cashdrawerentry.NormalizeCashDrawerMappingCode(item.Code)
}
