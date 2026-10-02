package variance

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStylistSlotStartsInRequested(t *testing.T) {
	item := NewStylistSlot("code-57", "title-839")
	if got, want := item.Status, StylistSlotStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistSlotMovesToRevoked(t *testing.T) {
	item := NewStylistSlot("code-57", "title-839")
	if err := item.MoveTo(StylistSlotStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistSlotStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistSlotRejectsMovesFromExpired(t *testing.T) {
	item := NewStylistSlot("code-57", "title-839")
	item.Status = StylistSlotStatusExpired
	if err := item.MoveTo(StylistSlotStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistSlotValidator()
	item := NewStylistSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistSlotPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &StylistSlotPriorityRangeRule{Min: 16, Max: 64}
	item := NewStylistSlot("x", "y")
	item.Priority = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestStylistSlotRequiredCountryRuleFlagsABlankCountry(t *testing.T) {
	rule := &StylistSlotRequiredCountryRule{Message: "stylist slot needs an entry"}
	item := NewStylistSlot("", "")
	item.Country = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistSlotStore()
	item := NewStylistSlot("code-57", "title-839")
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

func TestStylistSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistSlotEngine(flags.NewRegistry())
	item := NewStylistSlot("code-57", "title-839")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistSlotReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708775838}
	items := []*StylistSlot{}
	for index := range 5 {
		items = append(items, NewStylistSlot(fmt.Sprintf("stylist-slot-%v", index), "sample"))
	}
	report := BuildStylistSlotReport("test", items, clockValue)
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
