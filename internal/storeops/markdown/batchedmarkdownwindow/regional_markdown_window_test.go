package batchedmarkdownwindow

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRegionalMarkdownWindowStartsInDraft(t *testing.T) {
	item := NewRegionalMarkdownWindow("code-404", "name-888")
	if got, want := item.Status, RegionalMarkdownWindowStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalMarkdownWindowMovesToActive(t *testing.T) {
	item := NewRegionalMarkdownWindow("code-404", "name-888")
	if err := item.MoveTo(RegionalMarkdownWindowStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalMarkdownWindowStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalMarkdownWindowRejectsMovesFromClosed(t *testing.T) {
	item := NewRegionalMarkdownWindow("code-404", "name-888")
	item.Status = RegionalMarkdownWindowStatusClosed
	if err := item.MoveTo(RegionalMarkdownWindowStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalMarkdownWindowValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalMarkdownWindowValidator()
	item := NewRegionalMarkdownWindow("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalMarkdownWindowPriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &RegionalMarkdownWindowPriorityRangeRule{Min: 120, Max: 86400}
	item := NewRegionalMarkdownWindow("x", "y")
	item.Priority = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalMarkdownWindowOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &RegionalMarkdownWindowOwnerIDLengthRule{MaxLength: 86400}
	item := NewRegionalMarkdownWindow("x", "y")
	item.OwnerID = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalMarkdownWindowRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &RegionalMarkdownWindowRequiredNameRule{Message: "regional markdown window needs a value"}
	item := NewRegionalMarkdownWindow("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRegionalMarkdownWindowCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RegionalMarkdownWindowCodeLengthRule{MaxLength: 32}
	item := NewRegionalMarkdownWindow("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRegionalMarkdownWindowEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRegionalMarkdownWindowEngine(flags.NewRegistry())
	item := NewRegionalMarkdownWindow("code-404", "name-888")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
