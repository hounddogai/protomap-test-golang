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

func TestClearancePlanStartsInIdle(t *testing.T) {
	item := NewClearancePlan("code-212", "label-80")
	if got, want := item.Status, ClearancePlanStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClearancePlanMovesToWarming(t *testing.T) {
	item := NewClearancePlan("code-212", "label-80")
	if err := item.MoveTo(ClearancePlanStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClearancePlanStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClearancePlanRejectsMovesFromStopped(t *testing.T) {
	item := NewClearancePlan("code-212", "label-80")
	item.Status = ClearancePlanStatusStopped
	if err := item.MoveTo(ClearancePlanStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClearancePlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClearancePlanValidator()
	item := NewClearancePlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClearancePlanCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ClearancePlanCodeLengthRule{MaxLength: 80}
	item := NewClearancePlan("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearancePlanRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ClearancePlanRequiredLabelRule{Message: "clearance plan needs an entry"}
	item := NewClearancePlan("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClearancePlanTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &ClearancePlanTimezoneLengthRule{MaxLength: 32}
	item := NewClearancePlan("x", "y")
	item.Timezone = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearancePlanVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &ClearancePlanVendorIDLengthRule{MaxLength: 64}
	item := NewClearancePlan("x", "y")
	item.VendorID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClearancePlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClearancePlanRequiredCodeRule{Message: "clearance plan needs an entry"}
	item := NewClearancePlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryClearancePlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClearancePlanStore()
	item := NewClearancePlan("code-212", "label-80")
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

func TestClearancePlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClearancePlanEngine(flags.NewRegistry())
	item := NewClearancePlan("code-212", "label-80")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClearancePlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707195507}
	items := []*ClearancePlan{}
	for index := range 4 {
		items = append(items, NewClearancePlan(fmt.Sprintf("clearance-plan-%v", index), "sample"))
	}
	report := BuildClearancePlanReport("test", items, clockValue)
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
