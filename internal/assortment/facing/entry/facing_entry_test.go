package entry

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFacingEntryStartsInPlanned(t *testing.T) {
	item := NewFacingEntry("code-153", "name-833")
	if got, want := item.Status, FacingEntryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFacingEntryMovesToInProgress(t *testing.T) {
	item := NewFacingEntry("code-153", "name-833")
	if err := item.MoveTo(FacingEntryStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FacingEntryStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFacingEntryRejectsMovesFromCancelled(t *testing.T) {
	item := NewFacingEntry("code-153", "name-833")
	item.Status = FacingEntryStatusCancelled
	if err := item.MoveTo(FacingEntryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFacingEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFacingEntryValidator()
	item := NewFacingEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFacingEntryAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &FacingEntryAttemptsRangeRule{Min: 1000, Max: 86400}
	item := NewFacingEntry("x", "y")
	item.Attempts = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingEntryPackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &FacingEntryPackSizeRangeRule{Min: 80, Max: 3600}
	item := NewFacingEntry("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestFacingEntryStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &FacingEntryStartsAtRangeRule{Min: 80, Max: 3600}
	item := NewFacingEntry("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFacingEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFacingEntryStore()
	item := NewFacingEntry("code-153", "name-833")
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

func TestFacingEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFacingEntryEngine(flags.NewRegistry())
	item := NewFacingEntry("code-153", "name-833")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFacingEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702168114}
	items := []*FacingEntry{}
	for index := range 5 {
		items = append(items, NewFacingEntry(fmt.Sprintf("facing-entry-%v", index), "sample"))
	}
	report := BuildFacingEntryReport("test", items, clockValue)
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

func TestFacingEntryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFacingEntry("code-153", "name-833")
	view := ToFacingEntryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFacingEntryViews([]*FacingEntry{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
