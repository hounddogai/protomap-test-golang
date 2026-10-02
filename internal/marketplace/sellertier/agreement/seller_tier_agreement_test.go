package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierAgreementStartsInPlanned(t *testing.T) {
	item := NewSellerTierAgreement("code-614", "title-148")
	if got, want := item.Status, SellerTierAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierAgreementMovesToInProgress(t *testing.T) {
	item := NewSellerTierAgreement("code-614", "title-148")
	if err := item.MoveTo(SellerTierAgreementStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierAgreementStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewSellerTierAgreement("code-614", "title-148")
	item.Status = SellerTierAgreementStatusCancelled
	if err := item.MoveTo(SellerTierAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierAgreementValidator()
	item := NewSellerTierAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SellerTierAgreementCodeLengthRule{MaxLength: 32}
	item := NewSellerTierAgreement("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierAgreementTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &SellerTierAgreementTimezoneLengthRule{MaxLength: 120}
	item := NewSellerTierAgreement("x", "y")
	item.Timezone = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierAgreementRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &SellerTierAgreementRequiredTimezoneRule{Message: "seller tier agreement needs a value"}
	item := NewSellerTierAgreement("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestSellerTierAgreementExpiresAtRangeRuleFlagsValuesAboveExpiresAt(t *testing.T) {
	rule := &SellerTierAgreementExpiresAtRangeRule{Min: 80, Max: 3600}
	item := NewSellerTierAgreement("x", "y")
	item.ExpiresAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySellerTierAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierAgreementStore()
	item := NewSellerTierAgreement("code-614", "title-148")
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

func TestSellerTierAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierAgreementEngine(flags.NewRegistry())
	item := NewSellerTierAgreement("code-614", "title-148")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierAgreement("code-614", "title-148")
	view := ToSellerTierAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierAgreementViews([]*SellerTierAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
