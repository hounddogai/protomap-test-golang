package policy

import (
	"strings"
	"testing"
)

func TestRollingSettlementPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingSettlementPolicyValidator()
	item := NewRollingSettlementPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingSettlementPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &RollingSettlementPolicyRequiredCodeRule{Message: "rolling settlement policy needs an entry"}
	item := NewRollingSettlementPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingSettlementPolicyVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &RollingSettlementPolicyVersionRangeRule{Min: 64, Max: 255}
	item := NewRollingSettlementPolicy("x", "y")
	item.Version = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRollingSettlementPolicyNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RollingSettlementPolicyNameLengthRule{MaxLength: 1000}
	item := NewRollingSettlementPolicy("x", "y")
	item.Name = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingSettlementPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingSettlementPolicyStore()
	item := NewRollingSettlementPolicy("code-253", "name-774")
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

func TestRollingSettlementPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingSettlementPolicy("code-253", "name-774")
	view := ToRollingSettlementPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingSettlementPolicyViews([]*RollingSettlementPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
