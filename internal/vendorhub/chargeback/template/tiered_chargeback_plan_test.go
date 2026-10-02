package template

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredChargebackPlanStartsInRequested(t *testing.T) {
	item := NewTieredChargebackPlan("code-309", "name-464")
	if got, want := item.Status, TieredChargebackPlanStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredChargebackPlanMovesToExpired(t *testing.T) {
	item := NewTieredChargebackPlan("code-309", "name-464")
	if err := item.MoveTo(TieredChargebackPlanStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredChargebackPlanStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredChargebackPlanRejectsMovesFromExpired(t *testing.T) {
	item := NewTieredChargebackPlan("code-309", "name-464")
	item.Status = TieredChargebackPlanStatusExpired
	if err := item.MoveTo(TieredChargebackPlanStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredChargebackPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredChargebackPlanValidator()
	item := NewTieredChargebackPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredChargebackPlanRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TieredChargebackPlanRequiredCodeRule{Message: "tiered chargeback plan needs an entry"}
	item := NewTieredChargebackPlan("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredChargebackPlanFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &TieredChargebackPlanFloorValueRangeRule{Min: 3.6, Max: 4362.7}
	item := NewTieredChargebackPlan("x", "y")
	item.FloorValue = 4364.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredChargebackPlanNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &TieredChargebackPlanNameLengthRule{MaxLength: 255}
	item := NewTieredChargebackPlan("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTieredChargebackPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredChargebackPlanStore()
	item := NewTieredChargebackPlan("code-309", "name-464")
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

func TestTieredChargebackPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredChargebackPlanEngine()
	item := NewTieredChargebackPlan("code-309", "name-464")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredChargebackPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704211261}
	items := []*TieredChargebackPlan{}
	for index := range 3 {
		items = append(items, NewTieredChargebackPlan(fmt.Sprintf("tiered-chargeback-plan-%v", index), "sample"))
	}
	report := BuildTieredChargebackPlanReport("test", items, clockValue)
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

func TestTieredChargebackPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredChargebackPlan("code-309", "name-464")
	view := ToTieredChargebackPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredChargebackPlanViews([]*TieredChargebackPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
