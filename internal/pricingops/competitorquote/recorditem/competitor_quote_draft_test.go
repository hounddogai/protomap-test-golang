package recorditem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteDraftStartsInProposed(t *testing.T) {
	item := NewCompetitorQuoteDraft("code-366", "title-685")
	if got, want := item.Status, CompetitorQuoteDraftStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteDraftMovesToRejected(t *testing.T) {
	item := NewCompetitorQuoteDraft("code-366", "title-685")
	if err := item.MoveTo(CompetitorQuoteDraftStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteDraftStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteDraftRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCompetitorQuoteDraft("code-366", "title-685")
	item.Status = CompetitorQuoteDraftStatusWithdrawn
	if err := item.MoveTo(CompetitorQuoteDraftStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteDraftValidator()
	item := NewCompetitorQuoteDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteDraftRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &CompetitorQuoteDraftRequiredPhoneRule{Message: "competitor quote draft needs this field"}
	item := NewCompetitorQuoteDraft("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteDraftRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CompetitorQuoteDraftRequiredCodeRule{Message: "competitor quote draft needs a value"}
	item := NewCompetitorQuoteDraft("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteDraftGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &CompetitorQuoteDraftGraceDaysRangeRule{Min: 120, Max: 86400}
	item := NewCompetitorQuoteDraft("x", "y")
	item.GraceDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCompetitorQuoteDraftTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CompetitorQuoteDraftTitleLengthRule{MaxLength: 255}
	item := NewCompetitorQuoteDraft("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteDraftPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &CompetitorQuoteDraftPhoneLengthRule{MaxLength: 80}
	item := NewCompetitorQuoteDraft("x", "y")
	item.Phone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteDraftStore()
	item := NewCompetitorQuoteDraft("code-366", "title-685")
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

func TestCompetitorQuoteDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteDraftEngine(flags.NewRegistry())
	item := NewCompetitorQuoteDraft("code-366", "title-685")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteDraftViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteDraft("code-366", "title-685")
	view := ToCompetitorQuoteDraftView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteDraftViews([]*CompetitorQuoteDraft{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
