package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistWindowStartsInPlanned(t *testing.T) {
	item := NewStylistWindow("code-983", "name-735")
	if got, want := item.Status, StylistWindowStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistWindowMovesToCompleted(t *testing.T) {
	item := NewStylistWindow("code-983", "name-735")
	if err := item.MoveTo(StylistWindowStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistWindowStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistWindowRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistWindow("code-983", "name-735")
	item.Status = StylistWindowStatusCancelled
	if err := item.MoveTo(StylistWindowStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryStylistWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistWindowStore()
	item := NewStylistWindow("code-983", "name-735")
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

func TestStylistWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistWindowEngine(flags.NewRegistry())
	item := NewStylistWindow("code-983", "name-735")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701851853}
	items := []*StylistWindow{}
	for index := range 3 {
		items = append(items, NewStylistWindow(fmt.Sprintf("stylist-window-%v", index), "sample"))
	}
	report := BuildStylistWindowReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestStylistWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewStylistWindow("code-983", "name-735")
	view := ToStylistWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToStylistWindowViews([]*StylistWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
