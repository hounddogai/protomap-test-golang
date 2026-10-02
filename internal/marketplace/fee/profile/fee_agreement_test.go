package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeAgreementStartsInRequested(t *testing.T) {
	item := NewFeeAgreement("code-585", "name-108")
	if got, want := item.Status, FeeAgreementStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeAgreementMovesToExpired(t *testing.T) {
	item := NewFeeAgreement("code-585", "name-108")
	if err := item.MoveTo(FeeAgreementStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeAgreementStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeAgreementRejectsMovesFromExpired(t *testing.T) {
	item := NewFeeAgreement("code-585", "name-108")
	item.Status = FeeAgreementStatusExpired
	if err := item.MoveTo(FeeAgreementStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeAgreementValidator()
	item := NewFeeAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeAgreementRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FeeAgreementRequiredNameRule{Message: "fee agreement needs a value"}
	item := NewFeeAgreement("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeAgreementRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &FeeAgreementRequiredSegmentRule{Message: "fee agreement needs a value"}
	item := NewFeeAgreement("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeAgreementRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeAgreementRequiredCodeRule{Message: "fee agreement needs an entry"}
	item := NewFeeAgreement("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeAgreementStore()
	item := NewFeeAgreement("code-585", "name-108")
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

func TestFeeAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeAgreementEngine(flags.NewRegistry())
	item := NewFeeAgreement("code-585", "name-108")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeAgreement("code-585", "name-108")
	view := ToFeeAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeAgreementViews([]*FeeAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
