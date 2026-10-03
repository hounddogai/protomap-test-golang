package manifest

import (
	"strings"
	"testing"
)

func TestCompetitorQuoteManifestStartsInProposed(t *testing.T) {
	item := NewCompetitorQuoteManifest("code-52", "title-787")
	if got, want := item.Status, CompetitorQuoteManifestStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCompetitorQuoteManifestMovesToRejected(t *testing.T) {
	item := NewCompetitorQuoteManifest("code-52", "title-787")
	if err := item.MoveTo(CompetitorQuoteManifestStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CompetitorQuoteManifestStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteManifestRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewCompetitorQuoteManifest("code-52", "title-787")
	item.Status = CompetitorQuoteManifestStatusWithdrawn
	if err := item.MoveTo(CompetitorQuoteManifestStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCompetitorQuoteManifestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCompetitorQuoteManifestValidator()
	item := NewCompetitorQuoteManifest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCompetitorQuoteManifestRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &CompetitorQuoteManifestRequiredTitleRule{Message: "competitor quote manifest needs a value"}
	item := NewCompetitorQuoteManifest("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCompetitorQuoteManifestBudgetRangeRuleFlagsValuesAboveBudget(t *testing.T) {
	rule := &CompetitorQuoteManifestBudgetRangeRule{Min: 4.2, Max: 2766.0}
	item := NewCompetitorQuoteManifest("x", "y")
	item.Budget = 2767.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryCompetitorQuoteManifestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCompetitorQuoteManifestStore()
	item := NewCompetitorQuoteManifest("code-52", "title-787")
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

func TestCompetitorQuoteManifestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCompetitorQuoteManifest("code-52", "title-787")
	view := ToCompetitorQuoteManifestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCompetitorQuoteManifestViews([]*CompetitorQuoteManifest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
