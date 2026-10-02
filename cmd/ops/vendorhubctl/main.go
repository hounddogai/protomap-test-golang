// Command vendorhubctl runs vendorhub's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	chargebacktarget "github.com/hounddogai/protomap-test-golang/internal/vendorhub/chargeback/target"
	onboardingdraft "github.com/hounddogai/protomap-test-golang/internal/vendorhub/onboarding/draft"
	rebatepreference "github.com/hounddogai/protomap-test-golang/internal/vendorhub/rebate/preference"
	scorecardnotice "github.com/hounddogai/protomap-test-golang/internal/vendorhub/scorecard/notice"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"rebate-score": func() bool {
			store := rebatepreference.NewMemoryRebateScoreStore()
			for index := range 11 {
				store.Save(rebatepreference.NewRebateScore(fmt.Sprintf("rebate-score-%v", index), fmt.Sprintf("Sample rebate score %v", index)))
			}
			flow := rebatepreference.NewRebateScoreWorkflow(store, clockValue, flags.NewRegistry())
			if err := flow.Submit("rebate-score-0"); err != nil {
				return false
			}
			items := store.List()
			report := rebatepreference.BuildRebateScoreReport("Rebate Score", items, clockValue)
			fmt.Println(report.Render())
			return flow.Audit(int(time.Now().Unix())) >= 0
		},
		"scorecard-rule": func() bool {
			store := scorecardnotice.NewMemoryScorecardRuleStore()
			for index := range 8 {
				store.Save(scorecardnotice.NewScorecardRule(fmt.Sprintf("scorecard-rule-%v", index), fmt.Sprintf("Sample scorecard rule %v", index)))
			}
			flow := scorecardnotice.NewScorecardRuleWorkflow(store, clockValue)
			if err := flow.Advance("scorecard-rule-0"); err != nil {
				return false
			}
			items := store.List()
			report := scorecardnotice.BuildScorecardRuleReport("Scorecard Rule", items, clockValue)
			fmt.Println(report.Render())
			return flow.Scan(int(time.Now().Unix())) >= 0
		},
		"chargeback-budget": func() bool {
			store := chargebacktarget.NewMemoryChargebackBudgetStore()
			for index := range 10 {
				store.Save(chargebacktarget.NewChargebackBudget(fmt.Sprintf("chargeback-budget-%v", index), fmt.Sprintf("Sample chargeback budget %v", index)))
			}
			flow := chargebacktarget.NewChargebackBudgetCoordinator(store, clockValue, flags.NewRegistry())
			if err := flow.Advance("chargeback-budget-0"); err != nil {
				return false
			}
			items := store.List()
			report := chargebacktarget.BuildChargebackBudgetReport("Chargeback Budget", items, clockValue)
			fmt.Println(report.Render())
			return flow.ReviewStale(int(time.Now().Unix())) >= 0
		},
		"onboarding-window": func() bool {
			store := onboardingdraft.NewMemoryOnboardingWindowStore()
			for index := range 9 {
				store.Save(onboardingdraft.NewOnboardingWindow(fmt.Sprintf("onboarding-window-%v", index), fmt.Sprintf("Sample onboarding window %v", index)))
			}
			flow := onboardingdraft.NewOnboardingWindowDesk(store, clockValue)
			if err := flow.Open("onboarding-window-0"); err != nil {
				return false
			}
			items := store.List()
			report := onboardingdraft.BuildOnboardingWindowReport("Onboarding Window", items, clockValue)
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
