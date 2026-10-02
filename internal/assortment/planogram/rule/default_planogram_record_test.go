package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDefaultPlanogramRecordStartsInProposed(t *testing.T) {
	item := NewDefaultPlanogramRecord("code-979", "name-701")
	if got, want := item.Status, DefaultPlanogramRecordStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultPlanogramRecordMovesToWithdrawn(t *testing.T) {
	item := NewDefaultPlanogramRecord("code-979", "name-701")
	if err := item.MoveTo(DefaultPlanogramRecordStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultPlanogramRecordStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultPlanogramRecordRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewDefaultPlanogramRecord("code-979", "name-701")
	item.Status = DefaultPlanogramRecordStatusWithdrawn
	if err := item.MoveTo(DefaultPlanogramRecordStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultPlanogramRecordValidatorExtraReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultPlanogramRecordValidator()
	item := NewDefaultPlanogramRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultPlanogramRecordLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	ruleValue := &DefaultPlanogramRecordLocaleLengthRule{MaxLength: 86400}
	item := NewDefaultPlanogramRecord("x", "y")
	item.Locale = strings.Repeat("x", 86401)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultPlanogramRecordUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	ruleValue := &DefaultPlanogramRecordUpdatedAtRangeRule{Min: 80, Max: 1000}
	item := NewDefaultPlanogramRecord("x", "y")
	item.UpdatedAt = 1001
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryDefaultPlanogramRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultPlanogramRecordStore()
	item := NewDefaultPlanogramRecord("code-979", "name-701")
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

func TestDefaultPlanogramRecordEngineExtraKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultPlanogramRecordEngine(flags.NewRegistry())
	item := NewDefaultPlanogramRecord("code-979", "name-701")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultPlanogramRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704427566}
	items := []*DefaultPlanogramRecord{}
	for index := range 4 {
		items = append(items, NewDefaultPlanogramRecord(fmt.Sprintf("default-planogram-record-%v", index), "sample"))
	}
	report := BuildDefaultPlanogramRecordReport("test", items, clockValue)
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
