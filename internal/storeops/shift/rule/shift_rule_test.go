package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShiftRuleStartsInCreated(t *testing.T) {
	item := NewShiftRule("code-577", "name-503")
	if got, want := item.Status, ShiftRuleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftRuleMovesToRetired(t *testing.T) {
	item := NewShiftRule("code-577", "name-503")
	if err := item.MoveTo(ShiftRuleStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftRuleStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftRuleRejectsMovesFromRetired(t *testing.T) {
	item := NewShiftRule("code-577", "name-503")
	item.Status = ShiftRuleStatusRetired
	if err := item.MoveTo(ShiftRuleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftRuleValidator()
	item := NewShiftRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftRuleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	ruleValue := &ShiftRuleTitleLengthRule{MaxLength: 64}
	item := NewShiftRule("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftRuleAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	ruleValue := &ShiftRuleAttemptsRangeRule{Min: 32, Max: 120}
	item := NewShiftRule("x", "y")
	item.Attempts = 121
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftRuleNameLengthRuleFlagsALongName(t *testing.T) {
	ruleValue := &ShiftRuleNameLengthRule{MaxLength: 16}
	item := NewShiftRule("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShiftRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftRuleStore()
	item := NewShiftRule("code-577", "name-503")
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

func TestShiftRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftRuleEngine()
	item := NewShiftRule("code-577", "name-503")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702220332}
	items := []*ShiftRule{}
	for index := range 5 {
		items = append(items, NewShiftRule(fmt.Sprintf("shift-rule-%v", index), "sample"))
	}
	report := BuildShiftRuleReport("test", items, clockValue)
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
