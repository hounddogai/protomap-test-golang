package ledger

import (
	lookbooktier "github.com/hounddogai/protomap-test-golang/internal/clienteling/lookbook/tier"
)

func SummarizeScheduledLookbookQuotasForTier(items []*lookbooktier.ScheduledLookbookQuota) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.ProjectedTotal()
	}
	return totals
}

func DeriveOutreachTiersFromQuota(items []*lookbooktier.ScheduledLookbookQuota) []*OutreachTier {
	out := []*OutreachTier{}
	for _, item := range items {
		derived := NewOutreachTier(item.Code+"-next", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func RankOutreachTier(item *OutreachTier) string {
	return lookbooktier.ScheduledLookbookQuotaBucket(item.MeasuredValue())
}
