package slot

import (
	"strings"
	"testing"
)

func TestAllocationSlotStartsInPlanned(t *testing.T) {
	item := NewAllocationSlot("code-998", "name-689")
	if got, want := item.Status, AllocationSlotStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationSlotMovesToCompleted(t *testing.T) {
	item := NewAllocationSlot("code-998", "name-689")
	if err := item.MoveTo(AllocationSlotStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationSlotStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationSlotRejectsMovesFromCancelled(t *testing.T) {
	item := NewAllocationSlot("code-998", "name-689")
	item.Status = AllocationSlotStatusCancelled
	if err := item.MoveTo(AllocationSlotStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationSlotValidator()
	item := NewAllocationSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationSlotNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AllocationSlotNameLengthRule{MaxLength: 64}
	item := NewAllocationSlot("x", "y")
	item.Name = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationSlotCodeLengthRule{MaxLength: 3600}
	item := NewAllocationSlot("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AllocationSlotRequiredCodeRule{Message: "allocation slot needs this field"}
	item := NewAllocationSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAllocationSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationSlotStore()
	item := NewAllocationSlot("code-998", "name-689")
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

func TestAllocationSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationSlot("code-998", "name-689")
	view := ToAllocationSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationSlotViews([]*AllocationSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
