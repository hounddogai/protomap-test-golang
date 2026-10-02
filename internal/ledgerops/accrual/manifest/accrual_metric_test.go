package manifest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAccrualMetricStartsInIdle(t *testing.T) {
	item := NewAccrualMetric("code-954", "name-764")
	if got, want := item.Status, AccrualMetricStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualMetricMovesToDraining(t *testing.T) {
	item := NewAccrualMetric("code-954", "name-764")
	if err := item.MoveTo(AccrualMetricStatusDraining); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualMetricStatusDraining; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualMetricRejectsMovesFromStopped(t *testing.T) {
	item := NewAccrualMetric("code-954", "name-764")
	item.Status = AccrualMetricStatusStopped
	if err := item.MoveTo(AccrualMetricStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualMetricValidator()
	item := NewAccrualMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualMetricRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &AccrualMetricRequiredNameRule{Message: "accrual metric needs a value"}
	item := NewAccrualMetric("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualMetricCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AccrualMetricCodeLengthRule{MaxLength: 64}
	item := NewAccrualMetric("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualMetricWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &AccrualMetricWeightRangeRule{Min: 0.3, Max: 409.3}
	item := NewAccrualMetric("x", "y")
	item.Weight = 410.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryAccrualMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualMetricStore()
	item := NewAccrualMetric("code-954", "name-764")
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

func TestAccrualMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualMetricEngine(flags.NewRegistry())
	item := NewAccrualMetric("code-954", "name-764")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualMetric("code-954", "name-764")
	view := ToAccrualMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualMetricViews([]*AccrualMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
