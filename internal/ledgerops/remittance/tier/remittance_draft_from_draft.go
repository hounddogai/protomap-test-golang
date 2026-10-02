package tier

import (
	accrualdraft "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/draft"
)

func SummarizeAccrualDraftsForDraft(items []*accrualdraft.AccrualDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedVolume()
	}
	return totals
}

func DeriveRemittanceDraftsFromDraft(items []*accrualdraft.AccrualDraft) []*RemittanceDraft {
	out := []*RemittanceDraft{}
	for _, item := range items {
		derived := NewRemittanceDraft(item.Code+"-copy", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func ResolveRemittanceDraft(item *RemittanceDraft) string {
	return accrualdraft.ClassifyAccrualAgreement(item.MeasuredValue())
}
