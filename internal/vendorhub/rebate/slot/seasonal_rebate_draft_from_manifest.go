package slot

import (
	catalogfeedagreement "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/agreement"
)

func SummarizeTieredCatalogFeedManifestsForDraft(items []*catalogfeedagreement.TieredCatalogFeedManifest) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetValue()
	}
	return totals
}

func DeriveSeasonalRebateDraftsFromManifest(items []*catalogfeedagreement.TieredCatalogFeedManifest) []*SeasonalRebateDraft {
	out := []*SeasonalRebateDraft{}
	for _, item := range items {
		derived := NewSeasonalRebateDraft(item.Code+"-next", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchSeasonalRebateDraft(item *SeasonalRebateDraft) string {
	return catalogfeedagreement.NormalizeTieredCatalogFeedManifestCode(item.Code)
}
