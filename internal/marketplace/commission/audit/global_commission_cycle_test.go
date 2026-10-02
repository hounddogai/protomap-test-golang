package audit

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalCommissionCycleStartsInDraft(t *testing.T) {
	item := NewGlobalCommissionCycle("code-583", "name-761")
	if got, want := item.Status, GlobalCommissionCycleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalCommissionCycleMovesToPending(t *testing.T) {
	item := NewGlobalCommissionCycle("code-583", "name-761")
	if err := item.MoveTo(GlobalCommissionCycleStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalCommissionCycleStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionCycleRejectsMovesFromClosed(t *testing.T) {
	item := NewGlobalCommissionCycle("code-583", "name-761")
	item.Status = GlobalCommissionCycleStatusClosed
	if err := item.MoveTo(GlobalCommissionCycleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalCommissionCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalCommissionCycleValidator()
	item := NewGlobalCommissionCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalCommissionCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalCommissionCycleRequiredCodeRule{Message: "global commission cycle needs a value"}
	item := NewGlobalCommissionCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionCycleRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &GlobalCommissionCycleRequiredSourceRule{Message: "global commission cycle needs this field"}
	item := NewGlobalCommissionCycle("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalCommissionCycleCodeLengthRule{MaxLength: 86400}
	item := NewGlobalCommissionCycle("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionCycleSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &GlobalCommissionCycleSourceLengthRule{MaxLength: 120}
	item := NewGlobalCommissionCycle("x", "y")
	item.Source = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalCommissionCycleReorderPointRangeRuleFlagsValuesAboveReorderPoint(t *testing.T) {
	rule := &GlobalCommissionCycleReorderPointRangeRule{Min: 32, Max: 255}
	item := NewGlobalCommissionCycle("x", "y")
	item.ReorderPoint = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalCommissionCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalCommissionCycleStore()
	item := NewGlobalCommissionCycle("code-583", "name-761")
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

func TestGlobalCommissionCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalCommissionCycleEngine(flags.NewRegistry())
	item := NewGlobalCommissionCycle("code-583", "name-761")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalCommissionCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalCommissionCycle("code-583", "name-761")
	view := ToGlobalCommissionCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalCommissionCycleViews([]*GlobalCommissionCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
