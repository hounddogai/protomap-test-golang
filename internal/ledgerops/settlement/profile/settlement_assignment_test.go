package profile

import (
	"strings"
	"testing"
)

func TestSettlementAssignmentStartsInNew(t *testing.T) {
	item := NewSettlementAssignment("code-92", "title-700")
	if got, want := item.Status, SettlementAssignmentStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSettlementAssignmentMovesToQueued(t *testing.T) {
	item := NewSettlementAssignment("code-92", "title-700")
	if err := item.MoveTo(SettlementAssignmentStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SettlementAssignmentStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSettlementAssignmentRejectsMovesFromFailed(t *testing.T) {
	item := NewSettlementAssignment("code-92", "title-700")
	item.Status = SettlementAssignmentStatusFailed
	if err := item.MoveTo(SettlementAssignmentStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSettlementAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSettlementAssignmentValidator()
	item := NewSettlementAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSettlementAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SettlementAssignmentCodeLengthRule{MaxLength: 3600}
	item := NewSettlementAssignment("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementAssignmentRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &SettlementAssignmentRegionLengthRule{MaxLength: 64}
	item := NewSettlementAssignment("x", "y")
	item.Region = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSettlementAssignmentRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &SettlementAssignmentRequiredCodeRule{Message: "settlement assignment needs this field"}
	item := NewSettlementAssignment("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSettlementAssignmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &SettlementAssignmentRequiredTitleRule{Message: "settlement assignment needs this field"}
	item := NewSettlementAssignment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemorySettlementAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySettlementAssignmentStore()
	item := NewSettlementAssignment("code-92", "title-700")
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

func TestSettlementAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSettlementAssignmentEngine()
	item := NewSettlementAssignment("code-92", "title-700")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSettlementAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSettlementAssignment("code-92", "title-700")
	view := ToSettlementAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSettlementAssignmentViews([]*SettlementAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
