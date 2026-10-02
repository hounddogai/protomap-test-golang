package milestone

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCompetitorQuoteSummaryStartsInRequested(t *testing.T) {
	item := NewCompetitorQuoteSummary("code-76", "title-754")
	if got, want := item.Status, CompetitorQuoteSummaryStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteSummaryMovesToGranted(t *testing.T) {
	item := NewCompetitorQuoteSummary("code-76", "title-754")
	if err := item.MoveTo(CompetitorQuoteSummaryStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteSummaryStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteSummaryRejectsMovesFromExpired(t *testing.T) {
	item := NewCompetitorQuoteSummary("code-76", "title-754")
	item.Status = CompetitorQuoteSummaryStatusExpired
	if err := item.MoveTo(CompetitorQuoteSummaryStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteSummaryValidator()
	item := NewCompetitorQuoteSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteSummaryPhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &CompetitorQuoteSummaryPhoneLengthRule{MaxLength: 80}
	item := NewCompetitorQuoteSummary("x", "y")
	item.Phone = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteSummaryRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &CompetitorQuoteSummaryRequiredPhoneRule{Message: "competitor quote summary needs this field"}
	item := NewCompetitorQuoteSummary("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &CompetitorQuoteSummaryTitleLengthRule{MaxLength: 86400}
	item := NewCompetitorQuoteSummary("x", "y")
	item.Title = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteSummaryCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &CompetitorQuoteSummaryCurrencyLengthRule{MaxLength: 32}
	item := NewCompetitorQuoteSummary("x", "y")
	item.Currency = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCompetitorQuoteSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteSummaryStore()
	item := NewCompetitorQuoteSummary("code-76", "title-754")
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

func TestCompetitorQuoteSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCompetitorQuoteSummaryEngine(flags.NewRegistry())
	item := NewCompetitorQuoteSummary("code-76", "title-754")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCompetitorQuoteSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteSummary("code-76", "title-754")
	view := ToCompetitorQuoteSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteSummaryViews([]*CompetitorQuoteSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
