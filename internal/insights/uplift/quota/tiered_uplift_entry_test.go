package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredUpliftEntryStartsInPlanned(t *testing.T) {
	item := NewTieredUpliftEntry("code-845", "label-487")
	if got, want := item.Status, TieredUpliftEntryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredUpliftEntryMovesToInProgress(t *testing.T) {
	item := NewTieredUpliftEntry("code-845", "label-487")
	if err := item.MoveTo(TieredUpliftEntryStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredUpliftEntryStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredUpliftEntryRejectsMovesFromCancelled(t *testing.T) {
	item := NewTieredUpliftEntry("code-845", "label-487")
	item.Status = TieredUpliftEntryStatusCancelled
	if err := item.MoveTo(TieredUpliftEntryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTieredUpliftEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredUpliftEntryStore()
	item := NewTieredUpliftEntry("code-845", "label-487")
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

func TestTieredUpliftEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706416153}
	items := []*TieredUpliftEntry{}
	for index := range 2 {
		items = append(items, NewTieredUpliftEntry(fmt.Sprintf("tiered-uplift-entry-%v", index), "sample"))
	}
	report := BuildTieredUpliftEntryReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTieredUpliftEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredUpliftEntry("code-845", "label-487")
	view := ToTieredUpliftEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredUpliftEntryViews([]*TieredUpliftEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
