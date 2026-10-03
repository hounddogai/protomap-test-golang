package wishlistvariance

import (
	outreachdigest "github.com/hounddogai/protomap-test-golang/internal/clienteling/outreach/digest"
)

func SummarizePendingOutreachDraftsForSnapshot(items []*outreachdigest.PendingOutreachDraft) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetExposure()
	}
	return totals
}

func DeriveWishlistSnapshotsFromDraft(items []*outreachdigest.PendingOutreachDraft) []*WishlistSnapshot {
	out := []*WishlistSnapshot{}
	for _, item := range items {
		derived := NewWishlistSnapshot(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func BalanceWishlistSnapshot(item *WishlistSnapshot) float64 {
	return outreachdigest.AdaptiveOutreachDigestWeight(2, true)
}
