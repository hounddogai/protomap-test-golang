package draft

import (
	commissionmanifest "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/manifest"
)

func SummarizeCommissionClaimsForDraft(items []*commissionmanifest.CommissionClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DerivePayoutHoldDraftsFromClaim(items []*commissionmanifest.CommissionClaim) []*PayoutHoldDraft {
	out := []*PayoutHoldDraft{}
	for _, item := range items {
		derived := NewPayoutHoldDraft(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ProjectPayoutHoldDraft(item *PayoutHoldDraft) string {
	return commissionmanifest.NormalizeCommissionNoticeCode(item.Code)
}
