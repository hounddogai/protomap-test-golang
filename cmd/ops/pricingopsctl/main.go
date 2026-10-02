// Command pricingopsctl runs pricingops's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	competitorquotepreference "github.com/hounddogai/protomap-test-golang/internal/pricingops/competitorquote/preference"
	priceladdervariance "github.com/hounddogai/protomap-test-golang/internal/pricingops/priceladder/variance"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"competitor-quote-preference": func() bool {
			store := competitorquotepreference.NewMemoryCompetitorQuotePreferenceStore()
			for index := range 5 {
				store.Save(competitorquotepreference.NewCompetitorQuotePreference(fmt.Sprintf("competitor-quote-preference-%v", index), fmt.Sprintf("Sample competitor quote preference %v", index)))
			}
			flow := competitorquotepreference.NewCompetitorQuotePreferenceDesk(store, clockValue, flags.NewRegistry())
			if err := flow.Start("competitor-quote-preference-0"); err != nil {
				return false
			}
			items := store.List()
			report := competitorquotepreference.BuildCompetitorQuotePreferenceReport("Competitor Quote Preference", items, clockValue)
			fmt.Println(report.Render())
			return flow.Audit(int(time.Now().Unix())) >= 0
		},
		"price-ladder-variance": func() bool {
			store := priceladdervariance.NewMemoryPriceLadderVarianceStore()
			for index := range 9 {
				store.Save(priceladdervariance.NewPriceLadderVariance(fmt.Sprintf("price-ladder-variance-%v", index), fmt.Sprintf("Sample price ladder variance %v", index)))
			}
			flow := priceladdervariance.NewPriceLadderVarianceService(store, clockValue)
			if err := flow.Advance("price-ladder-variance-0"); err != nil {
				return false
			}
			items := store.List()
			report := priceladdervariance.BuildPriceLadderVarianceReport("Price Ladder Variance", items, clockValue)
			fmt.Println(report.Render())
			return flow.Scan(int(time.Now().Unix())) >= 0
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
