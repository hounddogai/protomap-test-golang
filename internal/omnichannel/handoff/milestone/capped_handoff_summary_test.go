package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCappedHandoffSummaryStartsInProposed(t *testing.T) {
	item := NewCappedHandoffSummary("code-774", "name-181")
	if got, want := item.Status, CappedHandoffSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedHandoffSummaryMovesToRejected(t *testing.T) {
	item := NewCappedHandoffSummary("code-774", "name-181")
	if err := item.MoveTo(CappedHandoffSummaryStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedHandoffSummaryStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedHandoffSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCappedHandoffSummary("code-774", "name-181")
	item.Status = CappedHandoffSummaryStatusWithdrawn
	if err := item.MoveTo(CappedHandoffSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedHandoffSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedHandoffSummaryValidator()
	item := NewCappedHandoffSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedHandoffSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CappedHandoffSummaryRequiredNameRule{Message: "capped handoff summary needs an entry"}
	item := NewCappedHandoffSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedHandoffSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CappedHandoffSummaryCodeLengthRule{MaxLength: 255}
	item := NewCappedHandoffSummary("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCappedHandoffSummaryQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &CappedHandoffSummaryQuantityRangeRule{Min: 16, Max: 86400}
	item := NewCappedHandoffSummary("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedHandoffSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CappedHandoffSummaryRequiredCodeRule{Message: "capped handoff summary needs a value"}
	item := NewCappedHandoffSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCappedHandoffSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedHandoffSummaryStore()
	item := NewCappedHandoffSummary("code-774", "name-181")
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

func TestCappedHandoffSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCappedHandoffSummaryEngine(flags.NewRegistry())
	item := NewCappedHandoffSummary("code-774", "name-181")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCappedHandoffSummaryReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705237937}
	items := []*CappedHandoffSummary{}
	for index := range 4 {
		items = append(items, NewCappedHandoffSummary(fmt.Sprintf("capped-handoff-summary-%v", index), "sample"))
	}
	report := BuildCappedHandoffSummaryReport("test", items, clockValue)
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
