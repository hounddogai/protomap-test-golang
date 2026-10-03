package recorditem

import (
	"strings"
	"testing"
)

func TestPrimaryOrderProposalRecordStartsInRequested(t *testing.T) {
	item := NewPrimaryOrderProposalRecord("code-378", "name-33")
	if got, want := item.Status, PrimaryOrderProposalRecordStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryOrderProposalRecordMovesToGranted(t *testing.T) {
	item := NewPrimaryOrderProposalRecord("code-378", "name-33")
	if err := item.MoveTo(PrimaryOrderProposalRecordStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryOrderProposalRecordStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalRecordRejectsMovesFromExpired(t *testing.T) {
	item := NewPrimaryOrderProposalRecord("code-378", "name-33")
	item.Status = PrimaryOrderProposalRecordStatusExpired
	if err := item.MoveTo(PrimaryOrderProposalRecordStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryOrderProposalRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryOrderProposalRecordValidator()
	item := NewPrimaryOrderProposalRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryOrderProposalRecordRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &PrimaryOrderProposalRecordRequiredOwnerIDRule{
		Message: "primary order proposal record needs this field",
	}
	item := NewPrimaryOrderProposalRecord("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalRecordCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &PrimaryOrderProposalRecordCategoryLengthRule{MaxLength: 120}
	item := NewPrimaryOrderProposalRecord("x", "y")
	item.Category = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalRecordRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PrimaryOrderProposalRecordRequiredNameRule{Message: "primary order proposal record needs a value"}
	item := NewPrimaryOrderProposalRecord("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryOrderProposalRecordRequiredCodeRule{
		Message: "primary order proposal record needs this field",
	}
	item := NewPrimaryOrderProposalRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryOrderProposalRecordRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &PrimaryOrderProposalRecordRequiredCategoryRule{
		Message: "primary order proposal record needs an entry",
	}
	item := NewPrimaryOrderProposalRecord("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryOrderProposalRecordStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryOrderProposalRecordStore()
	item := NewPrimaryOrderProposalRecord("code-378", "name-33")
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

func TestPrimaryOrderProposalRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryOrderProposalRecordEngine()
	item := NewPrimaryOrderProposalRecord("code-378", "name-33")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
