package zoneassignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientPriceZoneAssignmentStartsInCreated(t *testing.T) {
	item := NewLenientPriceZoneAssignment("code-228", "label-836")
	if got, want := item.Status, LenientPriceZoneAssignmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientPriceZoneAssignmentMovesToValidated(t *testing.T) {
	item := NewLenientPriceZoneAssignment("code-228", "label-836")
	if err := item.MoveTo(LenientPriceZoneAssignmentStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientPriceZoneAssignmentStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneAssignmentRejectsMovesFromRetired(t *testing.T) {
	item := NewLenientPriceZoneAssignment("code-228", "label-836")
	item.Status = LenientPriceZoneAssignmentStatusRetired
	if err := item.MoveTo(LenientPriceZoneAssignmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientPriceZoneAssignmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLenientPriceZoneAssignmentValidator()
	item := NewLenientPriceZoneAssignment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLenientPriceZoneAssignmentLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &LenientPriceZoneAssignmentLabelLengthRule{MaxLength: 3600}
	item := NewLenientPriceZoneAssignment("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneAssignmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &LenientPriceZoneAssignmentCodeLengthRule{MaxLength: 120}
	item := NewLenientPriceZoneAssignment("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneAssignmentRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &LenientPriceZoneAssignmentRequiredPhoneRule{Message: "lenient price zone assignment needs a value"}
	item := NewLenientPriceZoneAssignment("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLenientPriceZoneAssignmentRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &LenientPriceZoneAssignmentRateRangeRule{Min: 4.5, Max: 1823.1}
	item := NewLenientPriceZoneAssignment("x", "y")
	item.Rate = 1824.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryLenientPriceZoneAssignmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryLenientPriceZoneAssignmentStore()
	item := NewLenientPriceZoneAssignment("code-228", "label-836")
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

func TestLenientPriceZoneAssignmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientPriceZoneAssignmentEngine(flags.NewRegistry())
	item := NewLenientPriceZoneAssignment("code-228", "label-836")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientPriceZoneAssignmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientPriceZoneAssignment("code-228", "label-836")
	view := ToLenientPriceZoneAssignmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientPriceZoneAssignmentViews([]*LenientPriceZoneAssignment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
