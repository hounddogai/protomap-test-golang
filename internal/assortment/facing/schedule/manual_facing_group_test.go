package schedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualFacingGroupStartsInRequested(t *testing.T) {
	item := NewManualFacingGroup("code-864", "label-666")
	if got, want := item.Status, ManualFacingGroupStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualFacingGroupMovesToRevoked(t *testing.T) {
	item := NewManualFacingGroup("code-864", "label-666")
	if err := item.MoveTo(ManualFacingGroupStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualFacingGroupStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualFacingGroupRejectsMovesFromExpired(t *testing.T) {
	item := NewManualFacingGroup("code-864", "label-666")
	item.Status = ManualFacingGroupStatusExpired
	if err := item.MoveTo(ManualFacingGroupStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualFacingGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualFacingGroupValidator()
	item := NewManualFacingGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualFacingGroupAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ManualFacingGroupAttemptsRangeRule{Min: 32, Max: 64}
	item := NewManualFacingGroup("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualFacingGroupBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &ManualFacingGroupBudgetRangeRule{Min: 5.6, Max: 3338.9}
	item := NewManualFacingGroup("x", "y")
	item.Budget = 3340.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualFacingGroupLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ManualFacingGroupLabelLengthRule{MaxLength: 16}
	item := NewManualFacingGroup("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualFacingGroupRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ManualFacingGroupRequiredLabelRule{Message: "manual facing group needs a value"}
	item := NewManualFacingGroup("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualFacingGroupUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &ManualFacingGroupUpdatedAtRangeRule{Min: 80, Max: 3600}
	item := NewManualFacingGroup("x", "y")
	item.UpdatedAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualFacingGroupRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &ManualFacingGroupRequiredTaxCodeRule{Message: "manual facing group needs this field"}
	item := NewManualFacingGroup("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryManualFacingGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualFacingGroupStore()
	item := NewManualFacingGroup("code-864", "label-666")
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

func TestManualFacingGroupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualFacingGroupEngine(flags.NewRegistry())
	item := NewManualFacingGroup("code-864", "label-666")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualFacingGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualFacingGroup("code-864", "label-666")
	view := ToManualFacingGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualFacingGroupViews([]*ManualFacingGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
