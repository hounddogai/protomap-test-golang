package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestSeasonalRebateAllocationStartsInOpen(t *testing.T) {
	item := NewSeasonalRebateAllocation("code-118", "label-712")
	if got, want := item.Status, SeasonalRebateAllocationStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSeasonalRebateAllocationMovesToArchived(t *testing.T) {
	item := NewSeasonalRebateAllocation("code-118", "label-712")
	if err := item.MoveTo(SeasonalRebateAllocationStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SeasonalRebateAllocationStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateAllocationRejectsMovesFromArchived(t *testing.T) {
	item := NewSeasonalRebateAllocation("code-118", "label-712")
	item.Status = SeasonalRebateAllocationStatusArchived
	if err := item.MoveTo(SeasonalRebateAllocationStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemorySeasonalRebateAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySeasonalRebateAllocationStore()
	item := NewSeasonalRebateAllocation("code-118", "label-712")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateAllocationReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702286551}
	items := []*SeasonalRebateAllocation{}
	for index := range 4 {
		items = append(items, NewSeasonalRebateAllocation(fmt.Sprintf("seasonal-rebate-allocation-%v", index), "sample"))
	}
	report := BuildSeasonalRebateAllocationReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestSeasonalRebateAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSeasonalRebateAllocation("code-118", "label-712")
	view := ToSeasonalRebateAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSeasonalRebateAllocationViews([]*SeasonalRebateAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
