package assignment

import (
	catalogfeeddraft "github.com/hounddogai/protomap-test-golang/internal/vendorhub/catalogfeed/draft"
	disputeexception "github.com/hounddogai/protomap-test-golang/internal/vendorhub/dispute/exception"
)

func SummarizeCappedDisputeSegmentsForScore(items []*disputeexception.CappedDisputeSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveValue()
	}
	return totals
}

func DeriveStrictOnboardingScoresFromSegment(items []*disputeexception.CappedDisputeSegment) []*StrictOnboardingScore {
	out := []*StrictOnboardingScore{}
	for _, item := range items {
		derived := NewStrictOnboardingScore(item.Code+"-plan", item.DisplayLabel())
		out = append(out, derived)
	}
	return out
}

func MergeStrictOnboardingScore(item *StrictOnboardingScore) string {
	return disputeexception.NormalizeDisputeExceptionCode(item.Code)
}

func SummarizeManualCatalogFeedSegmentsForScore(items []*catalogfeeddraft.ManualCatalogFeedSegment) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.WeightedLoad()
	}
	return totals
}

func DeriveStrictOnboardingScoresFromSegmentExtra(items []*catalogfeeddraft.ManualCatalogFeedSegment) []*StrictOnboardingScore {
	out := []*StrictOnboardingScore{}
	for _, item := range items {
		derived := NewStrictOnboardingScore(item.Code+"-plan", item.Label())
		out = append(out, derived)
	}
	return out
}

func ScoreStrictOnboardingScore(item *StrictOnboardingScore) string {
	return catalogfeeddraft.NormalizeRollingCatalogFeedDraftCode(item.Code)
}
