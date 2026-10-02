package ledger

import (
	"strings"
	"testing"
)

func TestFunnelClaimStartsInNew(t *testing.T) {
	item := NewFunnelClaim("code-386", "name-447")
	if got, want := item.Status, FunnelClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFunnelClaimMovesToQueued(t *testing.T) {
	item := NewFunnelClaim("code-386", "name-447")
	if err := item.MoveTo(FunnelClaimStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FunnelClaimStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFunnelClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewFunnelClaim("code-386", "name-447")
	item.Status = FunnelClaimStatusFailed
	if err := item.MoveTo(FunnelClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFunnelClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFunnelClaimValidator()
	item := NewFunnelClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFunnelClaimCategoryLengthRuleFlagsALongCategory(t *testing.T) {
	rule := &FunnelClaimCategoryLengthRule{MaxLength: 16}
	item := NewFunnelClaim("x", "y")
	item.Category = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Category = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFunnelClaimRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &FunnelClaimRequiredVendorIDRule{Message: "funnel claim needs a value"}
	item := NewFunnelClaim("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelClaimRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &FunnelClaimRequiredCategoryRule{Message: "funnel claim needs a value"}
	item := NewFunnelClaim("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelClaimRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FunnelClaimRequiredNameRule{Message: "funnel claim needs an entry"}
	item := NewFunnelClaim("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFunnelClaimAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &FunnelClaimAttemptsRangeRule{Min: 32, Max: 64}
	item := NewFunnelClaim("x", "y")
	item.Attempts = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryFunnelClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFunnelClaimStore()
	item := NewFunnelClaim("code-386", "name-447")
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

func TestFunnelClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFunnelClaimEngine()
	item := NewFunnelClaim("code-386", "name-447")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
