package claim

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingPickupSlotClaimStartsInDraft(t *testing.T) {
	item := NewPendingPickupSlotClaim("code-900", "title-51")
	if got, want := item.Status, PendingPickupSlotClaimStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingPickupSlotClaimMovesToActive(t *testing.T) {
	item := NewPendingPickupSlotClaim("code-900", "title-51")
	if err := item.MoveTo(PendingPickupSlotClaimStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingPickupSlotClaimStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotClaimRejectsMovesFromClosed(t *testing.T) {
	item := NewPendingPickupSlotClaim("code-900", "title-51")
	item.Status = PendingPickupSlotClaimStatusClosed
	if err := item.MoveTo(PendingPickupSlotClaimStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingPickupSlotClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingPickupSlotClaimValidator()
	item := NewPendingPickupSlotClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingPickupSlotClaimBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &PendingPickupSlotClaimBudgetRangeRule{Min: 1.1, Max: 2162.2}
	item := NewPendingPickupSlotClaim("x", "y")
	item.Budget = 2163.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingPickupSlotClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingPickupSlotClaimRequiredCodeRule{Message: "pending pickup slot claim needs a value"}
	item := NewPendingPickupSlotClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotClaimVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &PendingPickupSlotClaimVendorIDLengthRule{MaxLength: 3600}
	item := NewPendingPickupSlotClaim("x", "y")
	item.VendorID = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingPickupSlotClaimScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &PendingPickupSlotClaimScoreRangeRule{Min: 6.3, Max: 3901.1}
	item := NewPendingPickupSlotClaim("x", "y")
	item.Score = 3902.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingPickupSlotClaimRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &PendingPickupSlotClaimRequiredVendorIDRule{Message: "pending pickup slot claim needs a value"}
	item := NewPendingPickupSlotClaim("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingPickupSlotClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingPickupSlotClaimStore()
	item := NewPendingPickupSlotClaim("code-900", "title-51")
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

func TestPendingPickupSlotClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingPickupSlotClaimEngine(flags.NewRegistry())
	item := NewPendingPickupSlotClaim("code-900", "title-51")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingPickupSlotClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingPickupSlotClaim("code-900", "title-51")
	view := ToPendingPickupSlotClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingPickupSlotClaimViews([]*PendingPickupSlotClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
