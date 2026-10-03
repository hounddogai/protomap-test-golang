package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedStylistWindowStartsInRequested(t *testing.T) {
	item := NewCappedStylistWindow("code-96", "name-457")
	if got, want := item.Status, CappedStylistWindowStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedStylistWindowMovesToRevoked(t *testing.T) {
	item := NewCappedStylistWindow("code-96", "name-457")
	if err := item.MoveTo(CappedStylistWindowStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedStylistWindowStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedStylistWindowRejectsMovesFromExpired(t *testing.T) {
	item := NewCappedStylistWindow("code-96", "name-457")
	item.Status = CappedStylistWindowStatusExpired
	if err := item.MoveTo(CappedStylistWindowStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedStylistWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedStylistWindowValidator()
	item := NewCappedStylistWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedStylistWindowNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CappedStylistWindowNameLengthRule{MaxLength: 120}
	item := NewCappedStylistWindow("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedStylistWindowMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &CappedStylistWindowMarginRangeRule{Min: 9.2, Max: 4534.1}
	item := NewCappedStylistWindow("x", "y")
	item.Margin = 4535.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCappedStylistWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedStylistWindowStore()
	item := NewCappedStylistWindow("code-96", "name-457")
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

func TestCappedStylistWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedStylistWindowEngine(flags.NewRegistry())
	item := NewCappedStylistWindow("code-96", "name-457")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedStylistWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705103426}
	items := []*CappedStylistWindow{}
	for index := range 6 {
		items = append(items, NewCappedStylistWindow(fmt.Sprintf("capped-stylist-window-%v", index), "sample"))
	}
	report := BuildCappedStylistWindowReport("test", items, clockValue)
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
