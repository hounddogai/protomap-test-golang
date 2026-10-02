package snapshot

import (
	localizationaudit "github.com/hounddogai/protomap-test-golang/internal/assortment/localization/audit"
)

func SummarizeBatchedLocalizationAgreementsForRecord(items []*localizationaudit.BatchedLocalizationAgreement) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetLoad()
	}
	return totals
}

func DeriveWeightedListingRecordsFromAgreement(items []*localizationaudit.BatchedLocalizationAgreement) []*WeightedListingRecord {
	out := []*WeightedListingRecord{}
	for _, item := range items {
		derived := NewWeightedListingRecord(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func AllocateWeightedListingRecord(item *WeightedListingRecord) string {
	return localizationaudit.BatchedLocalizationAgreementBucket(item.MeasuredValue())
}
