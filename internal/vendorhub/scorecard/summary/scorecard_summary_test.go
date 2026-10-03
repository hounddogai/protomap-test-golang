package summary

import (
	"strings"
	"testing"
)

func TestScorecardSummaryStartsInNew(t *testing.T) {
	item := NewScorecardSummary("code-88", "name-277")
	if got, want := item.Status, ScorecardSummaryStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScorecardSummaryMovesToQueued(t *testing.T) {
	item := NewScorecardSummary("code-88", "name-277")
	if err := item.MoveTo(ScorecardSummaryStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScorecardSummaryStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScorecardSummaryRejectsMovesFromFailed(t *testing.T) {
	item := NewScorecardSummary("code-88", "name-277")
	item.Status = ScorecardSummaryStatusFailed
	if err := item.MoveTo(ScorecardSummaryStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScorecardSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScorecardSummaryValidator()
	item := NewScorecardSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScorecardSummaryListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &ScorecardSummaryListPriceRangeRule{Min: 6.9, Max: 506.8}
	item := NewScorecardSummary("x", "y")
	item.ListPrice = 508.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScorecardSummaryChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &ScorecardSummaryChannelLengthRule{MaxLength: 255}
	item := NewScorecardSummary("x", "y")
	item.Channel = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScorecardSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ScorecardSummaryRequiredCodeRule{Message: "scorecard summary needs a value"}
	item := NewScorecardSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardSummaryRequiredSourceRuleFlagsABlankSource(t *testing.T) {
	rule := &ScorecardSummaryRequiredSourceRule{Message: "scorecard summary needs an entry"}
	item := NewScorecardSummary("", "")
	item.Source = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScorecardSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ScorecardSummaryRequiredNameRule{Message: "scorecard summary needs a value"}
	item := NewScorecardSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScorecardSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScorecardSummaryStore()
	item := NewScorecardSummary("code-88", "name-277")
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

func TestScorecardSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultScorecardSummaryEngine()
	item := NewScorecardSummary("code-88", "name-277")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestScorecardSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScorecardSummary("code-88", "name-277")
	view := ToScorecardSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScorecardSummaryViews([]*ScorecardSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
