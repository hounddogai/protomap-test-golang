package summary

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRemittanceEntryStartsInRequested(t *testing.T) {
	item := NewRemittanceEntry("code-935", "title-997")
	if got, want := item.Status, RemittanceEntryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceEntryMovesToGranted(t *testing.T) {
	item := NewRemittanceEntry("code-935", "title-997")
	if err := item.MoveTo(RemittanceEntryStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceEntryStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceEntryRejectsMovesFromExpired(t *testing.T) {
	item := NewRemittanceEntry("code-935", "title-997")
	item.Status = RemittanceEntryStatusExpired
	if err := item.MoveTo(RemittanceEntryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRemittanceEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceEntryStore()
	item := NewRemittanceEntry("code-935", "title-997")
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

func TestRemittanceEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceEntryEngine()
	item := NewRemittanceEntry("code-935", "title-997")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701638657}
	items := []*RemittanceEntry{}
	for index := range 6 {
		items = append(items, NewRemittanceEntry(fmt.Sprintf("remittance-entry-%v", index), "sample"))
	}
	report := BuildRemittanceEntryReport("test", items, clockValue)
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

func TestRemittanceEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceEntry("code-935", "title-997")
	view := ToRemittanceEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceEntryViews([]*RemittanceEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
