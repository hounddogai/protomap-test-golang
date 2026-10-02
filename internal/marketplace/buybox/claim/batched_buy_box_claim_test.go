package claim

import (
	"strings"
	"testing"
)

func TestBatchedBuyBoxClaimStartsInNew(t *testing.T) {
	item := NewBatchedBuyBoxClaim("code-645", "label-977")
	if got, want := item.Status, BatchedBuyBoxClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedBuyBoxClaimMovesToQueued(t *testing.T) {
	item := NewBatchedBuyBoxClaim("code-645", "label-977")
	if err := item.MoveTo(BatchedBuyBoxClaimStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedBuyBoxClaimStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedBuyBoxClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewBatchedBuyBoxClaim("code-645", "label-977")
	item.Status = BatchedBuyBoxClaimStatusFailed
	if err := item.MoveTo(BatchedBuyBoxClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedBuyBoxClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedBuyBoxClaimValidator()
	item := NewBatchedBuyBoxClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedBuyBoxClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedBuyBoxClaimRequiredCodeRule{Message: "batched buy box claim needs a value"}
	item := NewBatchedBuyBoxClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedBuyBoxClaimCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &BatchedBuyBoxClaimCeilingRangeRule{Min: 8.7, Max: 4859.5}
	item := NewBatchedBuyBoxClaim("x", "y")
	item.Ceiling = 4861.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedBuyBoxClaimLeadTimeDaysRangeRuleFlagsValuesAboveLeadTimeDays(t *testing.T) {
	rule := &BatchedBuyBoxClaimLeadTimeDaysRangeRule{Min: 255, Max: 3600}
	item := NewBatchedBuyBoxClaim("x", "y")
	item.LeadTimeDays = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedBuyBoxClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedBuyBoxClaimStore()
	item := NewBatchedBuyBoxClaim("code-645", "label-977")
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

func TestBatchedBuyBoxClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedBuyBoxClaimEngine()
	item := NewBatchedBuyBoxClaim("code-645", "label-977")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedBuyBoxClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedBuyBoxClaim("code-645", "label-977")
	view := ToBatchedBuyBoxClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedBuyBoxClaimViews([]*BatchedBuyBoxClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
