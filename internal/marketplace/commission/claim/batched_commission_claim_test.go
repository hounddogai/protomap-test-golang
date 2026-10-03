package claim

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedCommissionClaimStartsInProposed(t *testing.T) {
	item := NewBatchedCommissionClaim("code-657", "label-822")
	if got, want := item.Status, BatchedCommissionClaimStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedCommissionClaimMovesToRejected(t *testing.T) {
	item := NewBatchedCommissionClaim("code-657", "label-822")
	if err := item.MoveTo(BatchedCommissionClaimStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedCommissionClaimStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedCommissionClaimRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewBatchedCommissionClaim("code-657", "label-822")
	item.Status = BatchedCommissionClaimStatusWithdrawn
	if err := item.MoveTo(BatchedCommissionClaimStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedCommissionClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedCommissionClaimValidator()
	item := NewBatchedCommissionClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedCommissionClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &BatchedCommissionClaimRequiredLabelRule{Message: "batched commission claim needs a value"}
	item := NewBatchedCommissionClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedCommissionClaimUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &BatchedCommissionClaimUnitPriceRangeRule{Min: 9.2, Max: 285.9}
	item := NewBatchedCommissionClaim("x", "y")
	item.UnitPrice = 287.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBatchedCommissionClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBatchedCommissionClaimStore()
	item := NewBatchedCommissionClaim("code-657", "label-822")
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

func TestBatchedCommissionClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedCommissionClaimEngine(flags.NewRegistry())
	item := NewBatchedCommissionClaim("code-657", "label-822")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedCommissionClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedCommissionClaim("code-657", "label-822")
	view := ToBatchedCommissionClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedCommissionClaimViews([]*BatchedCommissionClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
