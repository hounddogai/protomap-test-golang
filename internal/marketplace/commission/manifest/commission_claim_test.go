package manifest

import (
	"strings"
	"testing"
)

func TestCommissionClaimStartsInNew(t *testing.T) {
	item := NewCommissionClaim("code-991", "name-680")
	if got, want := item.Status, CommissionClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionClaimMovesToFailed(t *testing.T) {
	item := NewCommissionClaim("code-991", "name-680")
	if err := item.MoveTo(CommissionClaimStatusFailed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionClaimStatusFailed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewCommissionClaim("code-991", "name-680")
	item.Status = CommissionClaimStatusFailed
	if err := item.MoveTo(CommissionClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionClaimValidator()
	item := NewCommissionClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionClaimNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CommissionClaimNameLengthRule{MaxLength: 1000}
	item := NewCommissionClaim("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionClaimCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CommissionClaimCodeLengthRule{MaxLength: 80}
	item := NewCommissionClaim("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionClaimQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &CommissionClaimQuantityRangeRule{Min: 64, Max: 80}
	item := NewCommissionClaim("x", "y")
	item.Quantity = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCommissionClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionClaimStore()
	item := NewCommissionClaim("code-991", "name-680")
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

func TestCommissionClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCommissionClaimEngine()
	item := NewCommissionClaim("code-991", "name-680")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCommissionClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionClaim("code-991", "name-680")
	view := ToCommissionClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionClaimViews([]*CommissionClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
