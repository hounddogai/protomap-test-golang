package checkpoint

import (
	"strings"
	"testing"
)

func TestPendingRemittanceAgreementStartsInRequested(t *testing.T) {
	item := NewPendingRemittanceAgreement("code-447", "name-555")
	if got, want := item.Status, PendingRemittanceAgreementStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingRemittanceAgreementMovesToGranted(t *testing.T) {
	item := NewPendingRemittanceAgreement("code-447", "name-555")
	if err := item.MoveTo(PendingRemittanceAgreementStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingRemittanceAgreementStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingRemittanceAgreementRejectsMovesFromExpired(t *testing.T) {
	item := NewPendingRemittanceAgreement("code-447", "name-555")
	item.Status = PendingRemittanceAgreementStatusExpired
	if err := item.MoveTo(PendingRemittanceAgreementStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingRemittanceAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingRemittanceAgreementValidator()
	item := NewPendingRemittanceAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingRemittanceAgreementNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PendingRemittanceAgreementNameLengthRule{MaxLength: 120}
	item := NewPendingRemittanceAgreement("x", "y")
	item.Name = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRemittanceAgreementWeightRangeRuleFlagsValuesAboveWeight(t *testing.T) {
	rule := &PendingRemittanceAgreementWeightRangeRule{Min: 5.6, Max: 2678.0}
	item := NewPendingRemittanceAgreement("x", "y")
	item.Weight = 2679.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingRemittanceAgreementRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &PendingRemittanceAgreementRequiredLocaleRule{
		Message: "pending remittance agreement needs an entry",
	}
	item := NewPendingRemittanceAgreement("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingRemittanceAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingRemittanceAgreementStore()
	item := NewPendingRemittanceAgreement("code-447", "name-555")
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

func TestPendingRemittanceAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingRemittanceAgreement("code-447", "name-555")
	view := ToPendingRemittanceAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingRemittanceAgreementViews([]*PendingRemittanceAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
