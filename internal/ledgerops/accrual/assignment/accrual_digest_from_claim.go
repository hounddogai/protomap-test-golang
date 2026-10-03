package assignment

import (
	reconciliationtier "github.com/hounddogai/protomap-test-golang/internal/ledgerops/reconciliation/tier"
)

func SummarizeReconciliationClaimsForDigest(items []*reconciliationtier.ReconciliationClaim) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.EffectiveExposure()
	}
	return totals
}

func DeriveAccrualDigestsFromClaim(items []*reconciliationtier.ReconciliationClaim) []*AccrualDigest {
	out := []*AccrualDigest{}
	for _, item := range items {
		derived := NewAccrualDigest(item.Code+"-copy", item.Label())
		out = append(out, derived)
	}
	return out
}

func MatchAccrualDigest(item *AccrualDigest) string {
	return reconciliationtier.NormalizeReconciliationNoticeCode(item.Code)
}
