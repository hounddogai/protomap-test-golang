package shrinkpreference

import (
	"strings"
	"testing"
)

func TestShrinkAgreementStartsInCreated(t *testing.T) {
	item := NewShrinkAgreement("code-316", "label-755")
	if got, want := item.Status, ShrinkAgreementStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkAgreementMovesToValidated(t *testing.T) {
	item := NewShrinkAgreement("code-316", "label-755")
	if err := item.MoveTo(ShrinkAgreementStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkAgreementStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkAgreementRejectsMovesFromRetired(t *testing.T) {
	item := NewShrinkAgreement("code-316", "label-755")
	item.Status = ShrinkAgreementStatusRetired
	if err := item.MoveTo(ShrinkAgreementStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkAgreementEngine()
	item := NewShrinkAgreement("code-316", "label-755")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShrinkAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewShrinkAgreement("code-316", "label-755")
	view := ToShrinkAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToShrinkAgreementViews([]*ShrinkAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
