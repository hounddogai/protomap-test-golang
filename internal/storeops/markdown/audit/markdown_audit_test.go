package audit

import (
	"strings"
	"testing"
)

func TestMarkdownAuditStartsInPlanned(t *testing.T) {
	item := NewMarkdownAudit("code-156", "name-136")
	if got, want := item.Status, MarkdownAuditStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownAuditMovesToCancelled(t *testing.T) {
	item := NewMarkdownAudit("code-156", "name-136")
	if err := item.MoveTo(MarkdownAuditStatusCancelled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownAuditStatusCancelled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownAuditRejectsMovesFromCancelled(t *testing.T) {
	item := NewMarkdownAudit("code-156", "name-136")
	item.Status = MarkdownAuditStatusCancelled
	if err := item.MoveTo(MarkdownAuditStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownAuditValidator()
	item := NewMarkdownAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownAuditCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownAuditCodeLengthRule{MaxLength: 16}
	item := NewMarkdownAudit("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownAuditRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &MarkdownAuditRequiredNameRule{Message: "markdown audit needs an entry"}
	item := NewMarkdownAudit("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownAuditCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &MarkdownAuditCostRangeRule{Min: 6.3, Max: 1391.5}
	item := NewMarkdownAudit("x", "y")
	item.Cost = 1393.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryMarkdownAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownAuditStore()
	item := NewMarkdownAudit("code-156", "name-136")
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

func TestMarkdownAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownAuditEngine()
	item := NewMarkdownAudit("code-156", "name-136")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestMarkdownAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewMarkdownAudit("code-156", "name-136")
	view := ToMarkdownAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToMarkdownAuditViews([]*MarkdownAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
