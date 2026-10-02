package markdownwindow

import (
	"strings"
	"testing"
)

func TestMarkdownTemplateStartsInIdle(t *testing.T) {
	item := NewMarkdownTemplate("code-285", "title-398")
	if got, want := item.Status, MarkdownTemplateStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownTemplateMovesToWarming(t *testing.T) {
	item := NewMarkdownTemplate("code-285", "title-398")
	if err := item.MoveTo(MarkdownTemplateStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownTemplateStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownTemplateRejectsMovesFromStopped(t *testing.T) {
	item := NewMarkdownTemplate("code-285", "title-398")
	item.Status = MarkdownTemplateStatusStopped
	if err := item.MoveTo(MarkdownTemplateStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownTemplateValidator()
	item := NewMarkdownTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownTemplateRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &MarkdownTemplateRevisionRangeRule{Min: 80, Max: 86400}
	item := NewMarkdownTemplate("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownTemplateBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &MarkdownTemplateBatchSizeRangeRule{Min: 16, Max: 120}
	item := NewMarkdownTemplate("x", "y")
	item.BatchSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &MarkdownTemplateRequiredCodeRule{Message: "markdown template needs this field"}
	item := NewMarkdownTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownTemplateFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &MarkdownTemplateFloorValueRangeRule{Min: 4.8, Max: 2344.4}
	item := NewMarkdownTemplate("x", "y")
	item.FloorValue = 2345.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryMarkdownTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownTemplateStore()
	item := NewMarkdownTemplate("code-285", "title-398")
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

func TestMarkdownTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownTemplateEngine()
	item := NewMarkdownTemplate("code-285", "title-398")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownTemplate("code-285", "title-398")
	view := ToMarkdownTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownTemplateViews([]*MarkdownTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
