// Command marketplacectl runs marketplace's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	commissionvariance "github.com/hounddogai/protomap-test-golang/internal/marketplace/commission/variance"
	payoutholdpolicy "github.com/hounddogai/protomap-test-golang/internal/marketplace/payouthold/policy"
	sellertierproposal "github.com/hounddogai/protomap-test-golang/internal/marketplace/sellertier/proposal"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"commission-audit": func() bool {
			store := commissionvariance.NewMemoryCommissionAuditStore()
			for index := range 7 {
				store.Save(commissionvariance.NewCommissionAudit(fmt.Sprintf("commission-audit-%v", index), fmt.Sprintf("Sample commission audit %v", index)))
			}
			flow := commissionvariance.NewCommissionAuditManager(store, clockValue, flags.NewRegistry())
			if err := flow.Open("commission-audit-0"); err != nil {
				return false
			}
			items := store.List()
			report := commissionvariance.BuildCommissionAuditReport("Commission Audit", items, clockValue)
			fmt.Println(report.Render())
			return flow.Audit(int(time.Now().Unix())) >= 0
		},
		"payout-hold-assignment": func() bool {
			store := payoutholdpolicy.NewMemoryPayoutHoldAssignmentStore()
			for index := range 9 {
				store.Save(payoutholdpolicy.NewPayoutHoldAssignment(fmt.Sprintf("payout-hold-assignment-%v", index), fmt.Sprintf("Sample payout hold assignment %v", index)))
			}
			flow := payoutholdpolicy.NewPayoutHoldAssignmentService(store, clockValue)
			if err := flow.Start("payout-hold-assignment-0"); err != nil {
				return false
			}
			items := store.List()
			report := payoutholdpolicy.BuildPayoutHoldAssignmentReport("Payout Hold Assignment", items, clockValue)
			fmt.Println(report.Render())
			return flow.Sweep(int(time.Now().Unix())) >= 0
		},
		"seller-tier-summary": func() bool {
			store := sellertierproposal.NewMemorySellerTierSummaryStore()
			for index := range 10 {
				store.Save(sellertierproposal.NewSellerTierSummary(fmt.Sprintf("seller-tier-summary-%v", index), fmt.Sprintf("Sample seller tier summary %v", index)))
			}
			flow := sellertierproposal.NewSellerTierSummaryDesk(store, clockValue, flags.NewRegistry())
			if err := flow.Start("seller-tier-summary-0"); err != nil {
				return false
			}
			items := store.List()
			report := sellertierproposal.BuildSellerTierSummaryReport("Seller Tier Summary", items, clockValue)
			fmt.Println(report.Render())
			return flow.ReviewStale(int(time.Now().Unix())) >= 0
		},
	}
	failed := 0
	for _, name := range slices.Sorted(maps.Keys(commands)) {
		command := commands[name]
		if !command() {
			fmt.Println(fmt.Sprintf("%v failed", name))
			failed += 1
		}
	}
	if failed > 0 {
		os.Exit(1)
	}
}
