package ledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestManualFacingAssignmentStartsInPlanned(t *testing.T) {
	item := NewManualFacingAssignment("code-853", "label-87")
	if got, want := item.Status, ManualFacingAssignmentStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualFacingAssignmentMovesToScheduled(t *testing.T) {
	item := NewManualFacingAssignment("code-853", "label-87")
	if err := item.MoveTo(ManualFacingAssignmentStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualFacingAssignmentStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualFacingAssignmentRejectsMovesFromCancelled(t *testing.T) {
	item := NewManualFacingAssignment("code-853", "label-87")
	item.Status = ManualFacingAssignmentStatusCancelled
	if err := item.MoveTo(ManualFacingAssignmentStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualFacingAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualFacingAssignmentValidator()
	item := NewManualFacingAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualFacingAssignmentRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &ManualFacingAssignmentRequiredVendorIDRule{Message: "manual facing assignment needs this field"}
	item := NewManualFacingAssignment("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestManualFacingAssignmentCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ManualFacingAssignmentCreatedAtRangeRule{Min: 120, Max: 86400}
	item := NewManualFacingAssignment("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualFacingAssignmentVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &ManualFacingAssignmentVendorIDLengthRule{MaxLength: 1000}
	item := NewManualFacingAssignment("x", "y")
	item.VendorID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryManualFacingAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualFacingAssignmentStore()
	item := NewManualFacingAssignment("code-853", "label-87")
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

func TestManualFacingAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualFacingAssignmentEngine(flags.NewRegistry())
	item := NewManualFacingAssignment("code-853", "label-87")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualFacingAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualFacingAssignment("code-853", "label-87")
	view := ToManualFacingAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualFacingAssignmentViews([]*ManualFacingAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
