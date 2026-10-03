package profile

import (
	settlementpolicy "github.com/hounddogai/protomap-test-golang/internal/ledgerops/settlement/policy"
)

func SummarizeRollingSettlementPoliciesForClaim(items []*settlementpolicy.RollingSettlementPolicy) map[string]float64 {
	totals := map[string]float64{}
	for _, item := range items {
		if item.IsTerminal() {
			continue
		}
		totals[item.GroupKey()] += item.NetTotal()
	}
	return totals
}

func DeriveWeightedSettlementClaimsFromPolicy(items []*settlementpolicy.RollingSettlementPolicy) []*WeightedSettlementClaim {
	out := []*WeightedSettlementClaim{}
	for _, item := range items {
		derived := NewWeightedSettlementClaim(item.Code+"-draft", item.Label())
		out = append(out, derived)
	}
	return out
}

func SettleWeightedSettlementClaim(item *WeightedSettlementClaim) string {
	return settlementpolicy.ClassifyRollingSettlementPolicy(item.AdjustedVolume())
}
