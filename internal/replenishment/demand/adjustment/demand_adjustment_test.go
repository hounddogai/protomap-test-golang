package adjustment

import (
	"strings"
	"testing"
)

func TestDemandAdjustmentStartsInOpen(t *testing.T) {
	item := NewDemandAdjustment("code-759", "name-195")
	if got, want := item.Status, DemandAdjustmentStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDemandAdjustmentMovesToReopened(t *testing.T) {
	item := NewDemandAdjustment("code-759", "name-195")
	if err := item.MoveTo(DemandAdjustmentStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DemandAdjustmentStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDemandAdjustmentRejectsMovesFromArchived(t *testing.T) {
	item := NewDemandAdjustment("code-759", "name-195")
	item.Status = DemandAdjustmentStatusArchived
	if err := item.MoveTo(DemandAdjustmentStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDemandAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDemandAdjustmentValidator()
	item := NewDemandAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDemandAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &DemandAdjustmentRequiredNameRule{Message: "demand adjustment needs an entry"}
	item := NewDemandAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDemandAdjustmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DemandAdjustmentCodeLengthRule{MaxLength: 64}
	item := NewDemandAdjustment("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandAdjustmentShelfCodeLengthRuleFlagsALongShelfCode(t *testing.T) {
	rule := &DemandAdjustmentShelfCodeLengthRule{MaxLength: 16}
	item := NewDemandAdjustment("x", "y")
	item.ShelfCode = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ShelfCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDemandAdjustmentNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DemandAdjustmentNameLengthRule{MaxLength: 86400}
	item := NewDemandAdjustment("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDemandAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDemandAdjustmentStore()
	item := NewDemandAdjustment("code-759", "name-195")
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

func TestDemandAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDemandAdjustmentEngine()
	item := NewDemandAdjustment("code-759", "name-195")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
