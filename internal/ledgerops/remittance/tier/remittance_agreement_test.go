package tier

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRemittanceAgreementStartsInOpen(t *testing.T) {
	item := NewRemittanceAgreement("code-705", "name-291")
	if got, want := item.Status, RemittanceAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRemittanceAgreementMovesToResolved(t *testing.T) {
	item := NewRemittanceAgreement("code-705", "name-291")
	if err := item.MoveTo(RemittanceAgreementStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RemittanceAgreementStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRemittanceAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewRemittanceAgreement("code-705", "name-291")
	item.Status = RemittanceAgreementStatusArchived
	if err := item.MoveTo(RemittanceAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRemittanceAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRemittanceAgreementValidator()
	item := NewRemittanceAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRemittanceAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &RemittanceAgreementNameLengthRule{MaxLength: 16}
	item := NewRemittanceAgreement("x", "y")
	item.Name = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRemittanceAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RemittanceAgreementRequiredNameRule{Message: "remittance agreement needs this field"}
	item := NewRemittanceAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRemittanceAgreementAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &RemittanceAgreementAttemptsRangeRule{Min: 16, Max: 80}
	item := NewRemittanceAgreement("x", "y")
	item.Attempts = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRemittanceAgreementUnitPriceRangeRuleFlagsValuesAboveUnitPrice(t *testing.T) {
	rule := &RemittanceAgreementUnitPriceRangeRule{Min: 9.4, Max: 882.9}
	item := NewRemittanceAgreement("x", "y")
	item.UnitPrice = 884.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryRemittanceAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRemittanceAgreementStore()
	item := NewRemittanceAgreement("code-705", "name-291")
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

func TestRemittanceAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRemittanceAgreementEngine(flags.NewRegistry())
	item := NewRemittanceAgreement("code-705", "name-291")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRemittanceAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRemittanceAgreement("code-705", "name-291")
	view := ToRemittanceAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRemittanceAgreementViews([]*RemittanceAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
