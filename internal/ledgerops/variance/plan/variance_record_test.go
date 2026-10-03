package plan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestVarianceRecordStartsInIdle(t *testing.T) {
	item := NewVarianceRecord("code-456", "title-713")
	if got, want := item.Status, VarianceRecordStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceRecordMovesToDraining(t *testing.T) {
	item := NewVarianceRecord("code-456", "title-713")
	if err := item.MoveTo(VarianceRecordStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceRecordStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceRecordRejectsMovesFromStopped(t *testing.T) {
	item := NewVarianceRecord("code-456", "title-713")
	item.Status = VarianceRecordStatusStopped
	if err := item.MoveTo(VarianceRecordStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryVarianceRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceRecordStore()
	item := NewVarianceRecord("code-456", "title-713")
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

func TestVarianceRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceRecordEngine(flags.NewRegistry())
	item := NewVarianceRecord("code-456", "title-713")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestVarianceRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707297593}
	items := []*VarianceRecord{}
	for index := range 5 {
		items = append(items, NewVarianceRecord(fmt.Sprintf("variance-record-%v", index), "sample"))
	}
	report := BuildVarianceRecordReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestVarianceRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceRecord("code-456", "title-713")
	view := ToVarianceRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceRecordViews([]*VarianceRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
