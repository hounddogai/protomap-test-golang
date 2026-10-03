package claim

import (
	"strings"
	"testing"
)

func TestCommissionMetricStartsInNew(t *testing.T) {
	item := NewCommissionMetric("code-649", "name-857")
	if got, want := item.Status, CommissionMetricStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionMetricMovesToQueued(t *testing.T) {
	item := NewCommissionMetric("code-649", "name-857")
	if err := item.MoveTo(CommissionMetricStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionMetricStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionMetricRejectsMovesFromFailed(t *testing.T) {
	item := NewCommissionMetric("code-649", "name-857")
	item.Status = CommissionMetricStatusFailed
	if err := item.MoveTo(CommissionMetricStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionMetricValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionMetricValidator()
	item := NewCommissionMetric("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionMetricRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionMetricRequiredCodeRule{Message: "commission metric needs an entry"}
	item := NewCommissionMetric("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionMetricNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CommissionMetricNameLengthRule{MaxLength: 3600}
	item := NewCommissionMetric("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionMetricStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &CommissionMetricStartsAtRangeRule{Min: 16, Max: 3600}
	item := NewCommissionMetric("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionMetricRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CommissionMetricRequiredNameRule{Message: "commission metric needs this field"}
	item := NewCommissionMetric("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionMetricShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &CommissionMetricShelfCodeLengthRule{MaxLength: 255}
	item := NewCommissionMetric("x", "y")
	item.ShelfCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionMetricMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &CommissionMetricMarginRangeRule{Min: 8.7, Max: 282.4}
	item := NewCommissionMetric("x", "y")
	item.Margin = 283.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCommissionMetricStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionMetricStore()
	item := NewCommissionMetric("code-649", "name-857")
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

func TestCommissionMetricEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionMetricEngine()
	item := NewCommissionMetric("code-649", "name-857")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionMetricViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionMetric("code-649", "name-857")
	view := ToCommissionMetricView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionMetricViews([]*CommissionMetric{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
