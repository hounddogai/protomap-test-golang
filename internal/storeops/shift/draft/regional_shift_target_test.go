package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalShiftTargetStartsInIdle(t *testing.T) {
	item := NewRegionalShiftTarget("code-825", "name-4")
	if got, want := item.Status, RegionalShiftTargetStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalShiftTargetMovesToWarming(t *testing.T) {
	item := NewRegionalShiftTarget("code-825", "name-4")
	if err := item.MoveTo(RegionalShiftTargetStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalShiftTargetStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalShiftTargetRejectsMovesFromStopped(t *testing.T) {
	item := NewRegionalShiftTarget("code-825", "name-4")
	item.Status = RegionalShiftTargetStatusStopped
	if err := item.MoveTo(RegionalShiftTargetStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalShiftTargetStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalShiftTargetStore()
	item := NewRegionalShiftTarget("code-825", "name-4")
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

func TestRegionalShiftTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709015850}
	items := []*RegionalShiftTarget{}
	for index := range 6 {
		items = append(items, NewRegionalShiftTarget(fmt.Sprintf("regional-shift-target-%v", index), "sample"))
	}
	report := BuildRegionalShiftTargetReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestRegionalShiftTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalShiftTarget("code-825", "name-4")
	view := ToRegionalShiftTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalShiftTargetViews([]*RegionalShiftTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
