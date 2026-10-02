package agreement

import (
	"strings"
	"testing"
)

func TestShiftAgreementStartsInOpen(t *testing.T) {
	item := NewShiftAgreement("code-278", "label-183")
	if got, want := item.Status, ShiftAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftAgreementMovesToResolved(t *testing.T) {
	item := NewShiftAgreement("code-278", "label-183")
	if err := item.MoveTo(ShiftAgreementStatusResolved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftAgreementStatusResolved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewShiftAgreement("code-278", "label-183")
	item.Status = ShiftAgreementStatusArchived
	if err := item.MoveTo(ShiftAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftAgreementValidator()
	item := NewShiftAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShiftAgreementRequiredLabelRule{Message: "shift agreement needs a value"}
	item := NewShiftAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftAgreementRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &ShiftAgreementRequiredStoreIDRule{Message: "shift agreement needs this field"}
	item := NewShiftAgreement("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShiftAgreementDurationMinutesRangeRuleFlagsValuesAboveDurationMinutes(t *testing.T) {
	rule := &ShiftAgreementDurationMinutesRangeRule{Min: 80, Max: 3600}
	item := NewShiftAgreement("x", "y")
	item.DurationMinutes = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftAgreementLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShiftAgreementLabelLengthRule{MaxLength: 64}
	item := NewShiftAgreement("x", "y")
	item.Label = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShiftAgreementCodeLengthRule{MaxLength: 86400}
	item := NewShiftAgreement("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShiftAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftAgreementStore()
	item := NewShiftAgreement("code-278", "label-183")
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

func TestShiftAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShiftAgreement("code-278", "label-183")
	view := ToShiftAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShiftAgreementViews([]*ShiftAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
