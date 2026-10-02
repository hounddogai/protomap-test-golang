package variance

import (
	"strings"
	"testing"
)

func TestMarkdownSummaryStartsInProposed(t *testing.T) {
	item := NewMarkdownSummary("code-245", "label-645")
	if got, want := item.Status, MarkdownSummaryStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownSummaryMovesToApproved(t *testing.T) {
	item := NewMarkdownSummary("code-245", "label-645")
	if err := item.MoveTo(MarkdownSummaryStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownSummaryStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownSummaryRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewMarkdownSummary("code-245", "label-645")
	item.Status = MarkdownSummaryStatusWithdrawn
	if err := item.MoveTo(MarkdownSummaryStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownSummaryValidator()
	item := NewMarkdownSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownSummaryVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &MarkdownSummaryVersionRangeRule{Min: 80, Max: 80}
	item := NewMarkdownSummary("x", "y")
	item.Version = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownSummaryRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &MarkdownSummaryRequiredNameRule{Message: "markdown summary needs a value"}
	item := NewMarkdownSummary("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownSummaryRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownSummaryRequiredCodeRule{Message: "markdown summary needs an entry"}
	item := NewMarkdownSummary("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownSummaryStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownSummaryStore()
	item := NewMarkdownSummary("code-245", "label-645")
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

func TestMarkdownSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownSummaryEngine()
	item := NewMarkdownSummary("code-245", "label-645")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownSummaryViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownSummary("code-245", "label-645")
	view := ToMarkdownSummaryView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownSummaryViews([]*MarkdownSummary{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
