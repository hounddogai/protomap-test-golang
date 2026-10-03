// Command assortmentctl runs assortment's jobs against sample data.
package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"time"

	rangereviewitem "github.com/hounddogai/protomap-test-golang/internal/assortment/rangereview/item"
	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func main() {
	clockValue := clock.System()
	commands := map[string]func() bool{
		"range-review-reservation": func() bool {
			store := rangereviewitem.NewMemoryRangeReviewReservationStore()
			for index := range 4 {
				store.Save(rangereviewitem.NewRangeReviewReservation(fmt.Sprintf("range-review-reservation-%v", index), fmt.Sprintf("Sample range review reservation %v", index)))
			}
			flow := rangereviewitem.NewRangeReviewReservationManager(store, clockValue)
			if err := flow.Submit("range-review-reservation-0"); err != nil {
				return false
			}
			items := store.List()
			report := rangereviewitem.BuildRangeReviewReservationReport("Range Review Reservation", items, clockValue)
			fmt.Println(report.Render())
			return flow.Audit(int(time.Now().Unix())) >= 0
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
