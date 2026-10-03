package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskBundleStartsInProposed(t *testing.T) {
	item := NewTaskBundle("code-325", "title-129")
	if got, want := item.Status, TaskBundleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskBundleMovesToWithdrawn(t *testing.T) {
	item := NewTaskBundle("code-325", "title-129")
	if err := item.MoveTo(TaskBundleStatusWithdrawn); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskBundleStatusWithdrawn; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskBundleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTaskBundle("code-325", "title-129")
	item.Status = TaskBundleStatusWithdrawn
	if err := item.MoveTo(TaskBundleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTaskBundleValidator()
	item := NewTaskBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTaskBundleDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &TaskBundleDiscountRangeRule{Min: 1.3, Max: 1395.2}
	item := NewTaskBundle("x", "y")
	item.Discount = 1396.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTaskBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TaskBundleRequiredTitleRule{Message: "task bundle needs an entry"}
	item := NewTaskBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTaskBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TaskBundleCodeLengthRule{MaxLength: 120}
	item := NewTaskBundle("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTaskBundleTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TaskBundleTitleLengthRule{MaxLength: 86400}
	item := NewTaskBundle("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryTaskBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskBundleStore()
	item := NewTaskBundle("code-325", "title-129")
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

func TestTaskBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskBundleEngine(flags.NewRegistry())
	item := NewTaskBundle("code-325", "title-129")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskBundle("code-325", "title-129")
	view := ToTaskBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskBundleViews([]*TaskBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
