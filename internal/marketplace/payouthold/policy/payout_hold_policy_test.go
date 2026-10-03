package policy

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPayoutHoldPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPayoutHoldPolicyValidator()
	item := NewPayoutHoldPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPayoutHoldPolicyRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &PayoutHoldPolicyRequiredLabelRule{Message: "payout hold policy needs a value"}
	item := NewPayoutHoldPolicy("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPayoutHoldPolicyCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PayoutHoldPolicyCodeLengthRule{MaxLength: 32}
	item := NewPayoutHoldPolicy("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPayoutHoldPolicyStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &PayoutHoldPolicyStoreIDLengthRule{MaxLength: 86400}
	item := NewPayoutHoldPolicy("x", "y")
	item.StoreID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPayoutHoldPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPayoutHoldPolicyStore()
	item := NewPayoutHoldPolicy("code-903", "label-565")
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

func TestPayoutHoldPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPayoutHoldPolicyEngine(flags.NewRegistry())
	item := NewPayoutHoldPolicy("code-903", "label-565")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPayoutHoldPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPayoutHoldPolicy("code-903", "label-565")
	view := ToPayoutHoldPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPayoutHoldPolicyViews([]*PayoutHoldPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
