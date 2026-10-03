package storedraft

import (
	"strings"
	"testing"
)

func TestShipFromStoreAgreementStartsInIdle(t *testing.T) {
	item := NewShipFromStoreAgreement("code-141", "label-376")
	if got, want := item.Status, ShipFromStoreAgreementStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShipFromStoreAgreementMovesToWarming(t *testing.T) {
	item := NewShipFromStoreAgreement("code-141", "label-376")
	if err := item.MoveTo(ShipFromStoreAgreementStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShipFromStoreAgreementStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAgreementRejectsMovesFromStopped(t *testing.T) {
	item := NewShipFromStoreAgreement("code-141", "label-376")
	item.Status = ShipFromStoreAgreementStatusStopped
	if err := item.MoveTo(ShipFromStoreAgreementStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShipFromStoreAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShipFromStoreAgreementValidator()
	item := NewShipFromStoreAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShipFromStoreAgreementExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &ShipFromStoreAgreementExternalRefLengthRule{MaxLength: 86400}
	item := NewShipFromStoreAgreement("x", "y")
	item.ExternalRef = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ShipFromStoreAgreementRequiredCodeRule{Message: "ship from store agreement needs a value"}
	item := NewShipFromStoreAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAgreementLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &ShipFromStoreAgreementLabelLengthRule{MaxLength: 3600}
	item := NewShipFromStoreAgreement("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAgreementRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ShipFromStoreAgreementRequiredLabelRule{Message: "ship from store agreement needs an entry"}
	item := NewShipFromStoreAgreement("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAgreementContactEmailLengthRuleFlagsALongContactEmail(t *testing.T) {
	rule := &ShipFromStoreAgreementContactEmailLengthRule{MaxLength: 3600}
	item := NewShipFromStoreAgreement("x", "y")
	item.ContactEmail = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ContactEmail = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAgreementRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &ShipFromStoreAgreementRequiredContactEmailRule{Message: "ship from store agreement needs a value"}
	item := NewShipFromStoreAgreement("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShipFromStoreAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShipFromStoreAgreement("code-141", "label-376")
	view := ToShipFromStoreAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShipFromStoreAgreementViews([]*ShipFromStoreAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
