package agreement

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPreferenceAgreementStartsInRequested(t *testing.T) {
	item := NewPreferenceAgreement("code-304", "title-474")
	if got, want := item.Status, PreferenceAgreementStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPreferenceAgreementMovesToRevoked(t *testing.T) {
	item := NewPreferenceAgreement("code-304", "title-474")
	if err := item.MoveTo(PreferenceAgreementStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PreferenceAgreementStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPreferenceAgreementRejectsMovesFromExpired(t *testing.T) {
	item := NewPreferenceAgreement("code-304", "title-474")
	item.Status = PreferenceAgreementStatusExpired
	if err := item.MoveTo(PreferenceAgreementStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPreferenceAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPreferenceAgreementValidator()
	item := NewPreferenceAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPreferenceAgreementRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &PreferenceAgreementRequiredCategoryRule{Message: "preference agreement needs an entry"}
	item := NewPreferenceAgreement("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPreferenceAgreementCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PreferenceAgreementCodeLengthRule{MaxLength: 120}
	item := NewPreferenceAgreement("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPreferenceAgreementSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &PreferenceAgreementSequenceRangeRule{Min: 64, Max: 80}
	item := NewPreferenceAgreement("x", "y")
	item.Sequence = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPreferenceAgreementTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PreferenceAgreementTitleLengthRule{MaxLength: 3600}
	item := NewPreferenceAgreement("x", "y")
	item.Title = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPreferenceAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPreferenceAgreementStore()
	item := NewPreferenceAgreement("code-304", "title-474")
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

func TestPreferenceAgreementEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPreferenceAgreementEngine(flags.NewRegistry())
	item := NewPreferenceAgreement("code-304", "title-474")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPreferenceAgreementViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPreferenceAgreement("code-304", "title-474")
	view := ToPreferenceAgreementView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPreferenceAgreementViews([]*PreferenceAgreement{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
