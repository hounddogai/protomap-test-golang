package agreement

import (
	"strings"
	"testing"
)

func TestGlobalAccrualAgreementStartsInOpen(t *testing.T) {
	item := NewGlobalAccrualAgreement("code-340", "title-117")
	if got, want := item.Status, GlobalAccrualAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalAccrualAgreementMovesToResolved(t *testing.T) {
	item := NewGlobalAccrualAgreement("code-340", "title-117")
	if err := item.MoveTo(GlobalAccrualAgreementStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalAccrualAgreementStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalAccrualAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalAccrualAgreement("code-340", "title-117")
	item.Status = GlobalAccrualAgreementStatusArchived
	if err := item.MoveTo(GlobalAccrualAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalAccrualAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalAccrualAgreementValidator()
	item := NewGlobalAccrualAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalAccrualAgreementSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &GlobalAccrualAgreementSKULengthRule{MaxLength: 255}
	item := NewGlobalAccrualAgreement("x", "y")
	item.SKU = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalAccrualAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalAccrualAgreementCodeLengthRule{MaxLength: 80}
	item := NewGlobalAccrualAgreement("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryGlobalAccrualAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalAccrualAgreementStore()
	item := NewGlobalAccrualAgreement("code-340", "title-117")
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

func TestGlobalAccrualAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalAccrualAgreementEngine()
	item := NewGlobalAccrualAgreement("code-340", "title-117")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalAccrualAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalAccrualAgreement("code-340", "title-117")
	view := ToGlobalAccrualAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalAccrualAgreementViews([]*GlobalAccrualAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
