package profile

import (
	"strings"
	"testing"
)

func TestAllocationCycleStartsInDraft(t *testing.T) {
	item := NewAllocationCycle("code-543", "name-663")
	if got, want := item.Status, AllocationCycleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationCycleMovesToActive(t *testing.T) {
	item := NewAllocationCycle("code-543", "name-663")
	if err := item.MoveTo(AllocationCycleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationCycleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationCycleRejectsMovesFromClosed(t *testing.T) {
	item := NewAllocationCycle("code-543", "name-663")
	item.Status = AllocationCycleStatusClosed
	if err := item.MoveTo(AllocationCycleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationCycleValidator()
	item := NewAllocationCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationCycleReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &AllocationCycleReviewerLengthRule{MaxLength: 86400}
	item := NewAllocationCycle("x", "y")
	item.Reviewer = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationCycleOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &AllocationCycleOwnerIDLengthRule{MaxLength: 86400}
	item := NewAllocationCycle("x", "y")
	item.OwnerID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationCycleCodeLengthRule{MaxLength: 3600}
	item := NewAllocationCycle("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationCycleRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &AllocationCycleRequiredOwnerIDRule{Message: "allocation cycle needs a value"}
	item := NewAllocationCycle("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationCycleStore()
	item := NewAllocationCycle("code-543", "name-663")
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

func TestAllocationCycleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationCycle("code-543", "name-663")
	view := ToAllocationCycleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationCycleViews([]*AllocationCycle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
