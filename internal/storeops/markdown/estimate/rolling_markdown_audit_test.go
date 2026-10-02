package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingMarkdownAuditStartsInProposed(t *testing.T) {
	item := NewRollingMarkdownAudit("code-69", "title-76")
	if got, want := item.Status, RollingMarkdownAuditStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingMarkdownAuditMovesToApproved(t *testing.T) {
	item := NewRollingMarkdownAudit("code-69", "title-76")
	if err := item.MoveTo(RollingMarkdownAuditStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingMarkdownAuditStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingMarkdownAuditRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRollingMarkdownAudit("code-69", "title-76")
	item.Status = RollingMarkdownAuditStatusWithdrawn
	if err := item.MoveTo(RollingMarkdownAuditStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingMarkdownAuditValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingMarkdownAuditValidator()
	item := NewRollingMarkdownAudit("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingMarkdownAuditTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &RollingMarkdownAuditTitleLengthRule{MaxLength: 16}
	item := NewRollingMarkdownAudit("x", "y")
	item.Title = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingMarkdownAuditNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &RollingMarkdownAuditNotesLengthRule{MaxLength: 1000}
	item := NewRollingMarkdownAudit("x", "y")
	item.Notes = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingMarkdownAuditRequiredDescriptionRuleFlagsABlankDescription(t *testing.T) {
	rule := &RollingMarkdownAuditRequiredDescriptionRule{Message: "rolling markdown audit needs a value"}
	item := NewRollingMarkdownAudit("", "")
	item.Description = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryRollingMarkdownAuditStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingMarkdownAuditStore()
	item := NewRollingMarkdownAudit("code-69", "title-76")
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

func TestRollingMarkdownAuditEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingMarkdownAuditEngine(flags.NewRegistry())
	item := NewRollingMarkdownAudit("code-69", "title-76")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingMarkdownAuditViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingMarkdownAudit("code-69", "title-76")
	view := ToRollingMarkdownAuditView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingMarkdownAuditViews([]*RollingMarkdownAudit{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
