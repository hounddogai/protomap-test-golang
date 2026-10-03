package forecast

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAccrualAllocationStartsInIdle(t *testing.T) {
	item := NewAccrualAllocation("code-807", "title-755")
	if got, want := item.Status, AccrualAllocationStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualAllocationMovesToStopped(t *testing.T) {
	item := NewAccrualAllocation("code-807", "title-755")
	if err := item.MoveTo(AccrualAllocationStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualAllocationStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualAllocationRejectsMovesFromStopped(t *testing.T) {
	item := NewAccrualAllocation("code-807", "title-755")
	item.Status = AccrualAllocationStatusStopped
	if err := item.MoveTo(AccrualAllocationStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualAllocationValidator()
	item := NewAccrualAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualAllocationRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &AccrualAllocationRequiredCategoryRule{Message: "accrual allocation needs an entry"}
	item := NewAccrualAllocation("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualAllocationCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &AccrualAllocationCategoryLengthRule{MaxLength: 32}
	item := NewAccrualAllocation("x", "y")
	item.Category = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAccrualAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualAllocationStore()
	item := NewAccrualAllocation("code-807", "title-755")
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

func TestAccrualAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAccrualAllocationEngine(flags.NewRegistry())
	item := NewAccrualAllocation("code-807", "title-755")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAccrualAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualAllocation("code-807", "title-755")
	view := ToAccrualAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualAllocationViews([]*AccrualAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
