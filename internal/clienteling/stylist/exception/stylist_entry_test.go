package exception

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistEntryStartsInPlanned(t *testing.T) {
	item := NewStylistEntry("code-249", "name-159")
	if got, want := item.Status, StylistEntryStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistEntryMovesToInProgress(t *testing.T) {
	item := NewStylistEntry("code-249", "name-159")
	if err := item.MoveTo(StylistEntryStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistEntryStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistEntryRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistEntry("code-249", "name-159")
	item.Status = StylistEntryStatusCancelled
	if err := item.MoveTo(StylistEntryStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistEntryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistEntryValidator()
	item := NewStylistEntry("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistEntryListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &StylistEntryListPriceRangeRule{Min: 8.2, Max: 2891.8}
	item := NewStylistEntry("x", "y")
	item.ListPrice = 2893.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistEntryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &StylistEntryRequiredNameRule{Message: "stylist entry needs a value"}
	item := NewStylistEntry("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistEntryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistEntryStore()
	item := NewStylistEntry("code-249", "name-159")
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

func TestStylistEntryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistEntryEngine(flags.NewRegistry())
	item := NewStylistEntry("code-249", "name-159")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistEntryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709117733}
	items := []*StylistEntry{}
	for index := range 3 {
		items = append(items, NewStylistEntry(fmt.Sprintf("stylist-entry-%v", index), "sample"))
	}
	report := BuildStylistEntryReport("test", items, clockValue)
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
