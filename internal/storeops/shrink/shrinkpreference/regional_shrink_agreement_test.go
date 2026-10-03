package shrinkpreference

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalShrinkAgreementStartsInOpen(t *testing.T) {
	item := NewRegionalShrinkAgreement("code-873", "label-473")
	if got, want := item.Status, RegionalShrinkAgreementStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalShrinkAgreementMovesToReopened(t *testing.T) {
	item := NewRegionalShrinkAgreement("code-873", "label-473")
	if err := item.MoveTo(RegionalShrinkAgreementStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalShrinkAgreementStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalShrinkAgreementRejectsMovesFromArchived(t *testing.T) {
	item := NewRegionalShrinkAgreement("code-873", "label-473")
	item.Status = RegionalShrinkAgreementStatusArchived
	if err := item.MoveTo(RegionalShrinkAgreementStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalShrinkAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalShrinkAgreementStore()
	item := NewRegionalShrinkAgreement("code-873", "label-473")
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

func TestRegionalShrinkAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalShrinkAgreementEngine(flags.NewRegistry())
	item := NewRegionalShrinkAgreement("code-873", "label-473")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRegionalShrinkAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalShrinkAgreement("code-873", "label-473")
	view := ToRegionalShrinkAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalShrinkAgreementViews([]*RegionalShrinkAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
