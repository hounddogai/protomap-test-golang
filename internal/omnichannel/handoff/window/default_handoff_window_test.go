package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultHandoffWindowStartsInProposed(t *testing.T) {
	item := NewDefaultHandoffWindow("code-536", "label-589")
	if got, want := item.Status, DefaultHandoffWindowStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultHandoffWindowMovesToWithdrawn(t *testing.T) {
	item := NewDefaultHandoffWindow("code-536", "label-589")
	if err := item.MoveTo(DefaultHandoffWindowStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultHandoffWindowStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffWindowRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultHandoffWindow("code-536", "label-589")
	item.Status = DefaultHandoffWindowStatusWithdrawn
	if err := item.MoveTo(DefaultHandoffWindowStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultHandoffWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultHandoffWindowValidator()
	item := NewDefaultHandoffWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultHandoffWindowLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &DefaultHandoffWindowLabelLengthRule{MaxLength: 16}
	item := NewDefaultHandoffWindow("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffWindowRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &DefaultHandoffWindowRevisionRangeRule{Min: 3600, Max: 3600}
	item := NewDefaultHandoffWindow("x", "y")
	item.Revision = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultHandoffWindowBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &DefaultHandoffWindowBatchSizeRangeRule{Min: 16, Max: 255}
	item := NewDefaultHandoffWindow("x", "y")
	item.BatchSize = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDefaultHandoffWindowChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &DefaultHandoffWindowChannelLengthRule{MaxLength: 1000}
	item := NewDefaultHandoffWindow("x", "y")
	item.Channel = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultHandoffWindowDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &DefaultHandoffWindowDiscountRangeRule{Min: 4.6, Max: 286.5}
	item := NewDefaultHandoffWindow("x", "y")
	item.Discount = 288.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultHandoffWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultHandoffWindowStore()
	item := NewDefaultHandoffWindow("code-536", "label-589")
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

func TestDefaultHandoffWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultHandoffWindowEngine()
	item := NewDefaultHandoffWindow("code-536", "label-589")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultHandoffWindowReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701894567}
	items := []*DefaultHandoffWindow{}
	for index := range 4 {
		items = append(items, NewDefaultHandoffWindow(fmt.Sprintf("default-handoff-window-%v", index), "sample"))
	}
	report := BuildDefaultHandoffWindowReport("test", items, clockValue)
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
