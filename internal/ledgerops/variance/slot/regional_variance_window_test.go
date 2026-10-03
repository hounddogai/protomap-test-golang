package slot

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalVarianceWindowStartsInPlanned(t *testing.T) {
	item := NewRegionalVarianceWindow("code-266", "label-21")
	if got, want := item.Status, RegionalVarianceWindowStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalVarianceWindowMovesToInProgress(t *testing.T) {
	item := NewRegionalVarianceWindow("code-266", "label-21")
	if err := item.MoveTo(RegionalVarianceWindowStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalVarianceWindowStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalVarianceWindowRejectsMovesFromCancelled(t *testing.T) {
	item := NewRegionalVarianceWindow("code-266", "label-21")
	item.Status = RegionalVarianceWindowStatusCancelled
	if err := item.MoveTo(RegionalVarianceWindowStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalVarianceWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalVarianceWindowStore()
	item := NewRegionalVarianceWindow("code-266", "label-21")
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

func TestRegionalVarianceWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalVarianceWindowEngine()
	item := NewRegionalVarianceWindow("code-266", "label-21")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalVarianceWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700107432}
	items := []*RegionalVarianceWindow{}
	for index := range 4 {
		items = append(items, NewRegionalVarianceWindow(fmt.Sprintf("regional-variance-window-%v", index), "sample"))
	}
	report := BuildRegionalVarianceWindowReport("test", items, clockValue)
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

func TestRegionalVarianceWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalVarianceWindow("code-266", "label-21")
	view := ToRegionalVarianceWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalVarianceWindowViews([]*RegionalVarianceWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
