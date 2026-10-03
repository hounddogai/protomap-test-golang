package bundle

import (
	scorecardledger "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/ledger"
)

func SummarizeFallbackScorecardLedgersForMapping(items []*scorecardledger.FallbackScorecardLedger) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedVolume()
	}
	return totals
}

func DeriveCatalogFeedMappingsFromLedger(items []*scorecardledger.FallbackScorecardLedger) []*CatalogFeedMapping {
	out := []*CatalogFeedMapping{}
	for _, item := range items {
		derived := NewCatalogFeedMapping(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreCatalogFeedMapping(item *CatalogFeedMapping) string {
	return scorecardledger.FallbackScorecardLedgerBucket(item.EffectiveLoad())
}
