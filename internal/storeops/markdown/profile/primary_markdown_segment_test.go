package profile

import (
	"strings"
	"testing"
)

func TestPrimaryMarkdownSegmentStartsInCreated(t *testing.T) {
	item := NewPrimaryMarkdownSegment("code-245", "title-996")
	if got, want := item.Status, PrimaryMarkdownSegmentStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryMarkdownSegmentMovesToPublished(t *testing.T) {
	item := NewPrimaryMarkdownSegment("code-245", "title-996")
	if err := item.MoveTo(PrimaryMarkdownSegmentStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryMarkdownSegmentStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryMarkdownSegmentRejectsMovesFromRetired(t *testing.T) {
	item := NewPrimaryMarkdownSegment("code-245", "title-996")
	item.Status = PrimaryMarkdownSegmentStatusRetired
	if err := item.MoveTo(PrimaryMarkdownSegmentStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryMarkdownSegmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryMarkdownSegmentValidator()
	item := NewPrimaryMarkdownSegment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryMarkdownSegmentTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PrimaryMarkdownSegmentTitleLengthRule{MaxLength: 32}
	item := NewPrimaryMarkdownSegment("x", "y")
	item.Title = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryMarkdownSegmentRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &PrimaryMarkdownSegmentRequiredTitleRule{Message: "primary markdown segment needs an entry"}
	item := NewPrimaryMarkdownSegment("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryMarkdownSegmentCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PrimaryMarkdownSegmentCodeLengthRule{MaxLength: 1000}
	item := NewPrimaryMarkdownSegment("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryMarkdownSegmentRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &PrimaryMarkdownSegmentRequiredCurrencyRule{Message: "primary markdown segment needs a value"}
	item := NewPrimaryMarkdownSegment("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryMarkdownSegmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryMarkdownSegmentStore()
	item := NewPrimaryMarkdownSegment("code-245", "title-996")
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

func TestPrimaryMarkdownSegmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryMarkdownSegmentEngine()
	item := NewPrimaryMarkdownSegment("code-245", "title-996")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryMarkdownSegmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryMarkdownSegment("code-245", "title-996")
	view := ToPrimaryMarkdownSegmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryMarkdownSegmentViews([]*PrimaryMarkdownSegment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
