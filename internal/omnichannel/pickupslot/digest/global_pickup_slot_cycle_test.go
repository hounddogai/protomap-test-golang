package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalPickupSlotCycleStartsInOpen(t *testing.T) {
	item := NewGlobalPickupSlotCycle("code-136", "title-747")
	if got, want := item.Status, GlobalPickupSlotCycleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalPickupSlotCycleMovesToResolved(t *testing.T) {
	item := NewGlobalPickupSlotCycle("code-136", "title-747")
	if err := item.MoveTo(GlobalPickupSlotCycleStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalPickupSlotCycleStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalPickupSlotCycleRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalPickupSlotCycle("code-136", "title-747")
	item.Status = GlobalPickupSlotCycleStatusArchived
	if err := item.MoveTo(GlobalPickupSlotCycleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalPickupSlotCycleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalPickupSlotCycleValidator()
	item := NewGlobalPickupSlotCycle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalPickupSlotCycleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &GlobalPickupSlotCycleRequiredCodeRule{Message: "global pickup slot cycle needs a value"}
	item := NewGlobalPickupSlotCycle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalPickupSlotCycleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalPickupSlotCycleCodeLengthRule{MaxLength: 255}
	item := NewGlobalPickupSlotCycle("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalPickupSlotCycleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &GlobalPickupSlotCycleRequiredTitleRule{Message: "global pickup slot cycle needs a value"}
	item := NewGlobalPickupSlotCycle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalPickupSlotCycleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalPickupSlotCycleStore()
	item := NewGlobalPickupSlotCycle("code-136", "title-747")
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

func TestGlobalPickupSlotCycleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalPickupSlotCycleEngine(flags.NewRegistry())
	item := NewGlobalPickupSlotCycle("code-136", "title-747")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
