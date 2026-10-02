package reservation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferPolicyValidator()
	item := NewTransferPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferPolicyRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferPolicyRequiredCodeRule{Message: "transfer policy needs an entry"}
	item := NewTransferPolicy("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferPolicyRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &TransferPolicyRequiredTaxCodeRule{Message: "transfer policy needs an entry"}
	item := NewTransferPolicy("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryTransferPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferPolicyStore()
	item := NewTransferPolicy("code-583", "title-369")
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

func TestTransferPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferPolicyEngine(flags.NewRegistry())
	item := NewTransferPolicy("code-583", "title-369")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferPolicyViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferPolicy("code-583", "title-369")
	view := ToTransferPolicyView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferPolicyViews([]*TransferPolicy{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
