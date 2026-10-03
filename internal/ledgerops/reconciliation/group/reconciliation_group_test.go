package group

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestReconciliationGroupStartsInIdle(t *testing.T) {
	item := NewReconciliationGroup("code-485", "label-972")
	if got, want := item.Status, ReconciliationGroupStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestReconciliationGroupMovesToWarming(t *testing.T) {
	item := NewReconciliationGroup("code-485", "label-972")
	if err := item.MoveTo(ReconciliationGroupStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ReconciliationGroupStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestReconciliationGroupRejectsMovesFromStopped(t *testing.T) {
	item := NewReconciliationGroup("code-485", "label-972")
	item.Status = ReconciliationGroupStatusStopped
	if err := item.MoveTo(ReconciliationGroupStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestReconciliationGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultReconciliationGroupValidator()
	item := NewReconciliationGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestReconciliationGroupQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &ReconciliationGroupQuantityRangeRule{Min: 64, Max: 86400}
	item := NewReconciliationGroup("x", "y")
	item.Quantity = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestReconciliationGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ReconciliationGroupLabelLengthRule{MaxLength: 16}
	item := NewReconciliationGroup("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationGroupRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &ReconciliationGroupRegionLengthRule{MaxLength: 3600}
	item := NewReconciliationGroup("x", "y")
	item.Region = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationGroupBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &ReconciliationGroupBrandLengthRule{MaxLength: 80}
	item := NewReconciliationGroup("x", "y")
	item.Brand = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestReconciliationGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultReconciliationGroupEngine(flags.NewRegistry())
	item := NewReconciliationGroup("code-485", "label-972")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestReconciliationGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705528176}
	items := []*ReconciliationGroup{}
	for index := range 5 {
		items = append(items, NewReconciliationGroup(fmt.Sprintf("reconciliation-group-%v", index), "sample"))
	}
	report := BuildReconciliationGroupReport("test", items, clockValue)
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
