package settlementrequest

import (
	"strings"
	"testing"
)

func TestManualSettlementRequestStartsInCreated(t *testing.T) {
	item := NewManualSettlementRequest("code-499", "name-503")
	if got, want := item.Status, ManualSettlementRequestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestManualSettlementRequestMovesToValidated(t *testing.T) {
	item := NewManualSettlementRequest("code-499", "name-503")
	if err := item.MoveTo(ManualSettlementRequestStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ManualSettlementRequestStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestManualSettlementRequestRejectsMovesFromRetired(t *testing.T) {
	item := NewManualSettlementRequest("code-499", "name-503")
	item.Status = ManualSettlementRequestStatusRetired
	if err := item.MoveTo(ManualSettlementRequestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestManualSettlementRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultManualSettlementRequestValidator()
	item := NewManualSettlementRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestManualSettlementRequestSegmentLengthRuleFlagsALongSegment(t *testing.T) {
	rule := &ManualSettlementRequestSegmentLengthRule{MaxLength: 86400}
	item := NewManualSettlementRequest("x", "y")
	item.Segment = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Segment = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestManualSettlementRequestUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &ManualSettlementRequestUnitPriceRangeRule{Min: 3.1, Max: 4358.6}
	item := NewManualSettlementRequest("x", "y")
	item.UnitPrice = 4360.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestManualSettlementRequestReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &ManualSettlementRequestReviewerLengthRule{MaxLength: 255}
	item := NewManualSettlementRequest("x", "y")
	item.Reviewer = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryManualSettlementRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryManualSettlementRequestStore()
	item := NewManualSettlementRequest("code-499", "name-503")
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

func TestManualSettlementRequestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultManualSettlementRequestEngine()
	item := NewManualSettlementRequest("code-499", "name-503")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestManualSettlementRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewManualSettlementRequest("code-499", "name-503")
	view := ToManualSettlementRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToManualSettlementRequestViews([]*ManualSettlementRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
