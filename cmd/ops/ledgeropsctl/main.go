// Command ledgeropsctl runs ledgerops's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
	accrualdraft "github.com/hounddogai/protomap-test-golang/internal/ledgerops/accrual/draft"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"accrual-draft": func() bool {
			store := accrualdraft.NewMemoryAccrualDraftStore()
			for index := range 10 {
				store.Save(accrualdraft.NewAccrualDraft(fmt.Sprintf("accrual-draft-%v", index), fmt.Sprintf("Sample accrual draft %v", index)))
			}
			flow := accrualdraft.NewAccrualDraftDesk(store, clockValue, flags.NewRegistry())
			if err := flow.Submit("accrual-draft-0"); err != nil {
				return false
			}
			items := store.List()
			report := accrualdraft.BuildAccrualDraftReport("Accrual Draft", items, clockValue)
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
