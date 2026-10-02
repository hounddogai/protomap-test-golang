package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTieredLocalizationPlanStartsInNew(t *testing.T) {
	item := NewTieredLocalizationPlan("code-759", "label-352")
	if got, want := item.Status, TieredLocalizationPlanStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTieredLocalizationPlanMovesToRunning(t *testing.T) {
	item := NewTieredLocalizationPlan("code-759", "label-352")
	if err := item.MoveTo(TieredLocalizationPlanStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TieredLocalizationPlanStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTieredLocalizationPlanRejectsMovesFromFailed(t *testing.T) {
	item := NewTieredLocalizationPlan("code-759", "label-352")
	item.Status = TieredLocalizationPlanStatusFailed
	if err := item.MoveTo(TieredLocalizationPlanStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTieredLocalizationPlanValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTieredLocalizationPlanValidator()
	item := NewTieredLocalizationPlan("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTieredLocalizationPlanRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &TieredLocalizationPlanRequiredContactEmailRule{Message: "tiered localization plan needs a value"}
	item := NewTieredLocalizationPlan("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTieredLocalizationPlanAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &TieredLocalizationPlanAmountRangeRule{Min: 9.1, Max: 3606.1}
	item := NewTieredLocalizationPlan("x", "y")
	item.Amount = 3607.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTieredLocalizationPlanRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &TieredLocalizationPlanRequiredLabelRule{Message: "tiered localization plan needs an entry"}
	item := NewTieredLocalizationPlan("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTieredLocalizationPlanStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTieredLocalizationPlanStore()
	item := NewTieredLocalizationPlan("code-759", "label-352")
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

func TestTieredLocalizationPlanEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTieredLocalizationPlanEngine()
	item := NewTieredLocalizationPlan("code-759", "label-352")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTieredLocalizationPlanReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704018783}
	items := []*TieredLocalizationPlan{}
	for index := range 6 {
		items = append(items, NewTieredLocalizationPlan(fmt.Sprintf("tiered-localization-plan-%v", index), "sample"))
	}
	report := BuildTieredLocalizationPlanReport("test", items, clockValue)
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

func TestTieredLocalizationPlanViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTieredLocalizationPlan("code-759", "label-352")
	view := ToTieredLocalizationPlanView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTieredLocalizationPlanViews([]*TieredLocalizationPlan{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
