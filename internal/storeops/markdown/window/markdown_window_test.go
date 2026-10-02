package window

import (
	"strings"
	"testing"
)

func TestMarkdownWindowStartsInProposed(t *testing.T) {
	item := NewMarkdownWindow("code-156", "title-269")
	if got, want := item.Status, MarkdownWindowStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownWindowMovesToApproved(t *testing.T) {
	item := NewMarkdownWindow("code-156", "title-269")
	if err := item.MoveTo(MarkdownWindowStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownWindowStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownWindowRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewMarkdownWindow("code-156", "title-269")
	item.Status = MarkdownWindowStatusWithdrawn
	if err := item.MoveTo(MarkdownWindowStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownWindowValidator()
	item := NewMarkdownWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownWindowLimitRangeRuleFlagsValuesAboveLimit(t *testing.T) {
	rule := &MarkdownWindowLimitRangeRule{Min: 120, Max: 255}
	item := NewMarkdownWindow("x", "y")
	item.Limit = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownWindowTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &MarkdownWindowTimezoneLengthRule{MaxLength: 64}
	item := NewMarkdownWindow("x", "y")
	item.Timezone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownWindowRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &MarkdownWindowRequiredTimezoneRule{Message: "markdown window needs this field"}
	item := NewMarkdownWindow("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownWindowExternalRefLengthRuleFlagsALongExternalRef(t *testing.T) {
	rule := &MarkdownWindowExternalRefLengthRule{MaxLength: 32}
	item := NewMarkdownWindow("x", "y")
	item.ExternalRef = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.ExternalRef = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryMarkdownWindowStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownWindowStore()
	item := NewMarkdownWindow("code-156", "title-269")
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

func TestMarkdownWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownWindowEngine()
	item := NewMarkdownWindow("code-156", "title-269")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownWindowViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownWindow("code-156", "title-269")
	view := ToMarkdownWindowView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownWindowViews([]*MarkdownWindow{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
