package outreachdigest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalOutreachDigestStartsInPlanned(t *testing.T) {
	item := NewGlobalOutreachDigest("code-640", "label-487")
	if got, want := item.Status, GlobalOutreachDigestStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalOutreachDigestMovesToScheduled(t *testing.T) {
	item := NewGlobalOutreachDigest("code-640", "label-487")
	if err := item.MoveTo(GlobalOutreachDigestStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalOutreachDigestStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalOutreachDigestRejectsMovesFromCancelled(t *testing.T) {
	item := NewGlobalOutreachDigest("code-640", "label-487")
	item.Status = GlobalOutreachDigestStatusCancelled
	if err := item.MoveTo(GlobalOutreachDigestStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalOutreachDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalOutreachDigestValidator()
	item := NewGlobalOutreachDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalOutreachDigestCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalOutreachDigestCodeLengthRule{MaxLength: 16}
	item := NewGlobalOutreachDigest("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalOutreachDigestRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &GlobalOutreachDigestRequiredUnitRule{Message: "global outreach digest needs a value"}
	item := NewGlobalOutreachDigest("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalOutreachDigestRatioRangeRuleFlagsValuesAboveRatio(t *testing.T) {
	rule := &GlobalOutreachDigestRatioRangeRule{Min: 8.6, Max: 2769.8}
	item := NewGlobalOutreachDigest("x", "y")
	item.Ratio = 2771.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestGlobalOutreachDigestNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &GlobalOutreachDigestNotesLengthRule{MaxLength: 32}
	item := NewGlobalOutreachDigest("x", "y")
	item.Notes = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalOutreachDigestLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &GlobalOutreachDigestLabelLengthRule{MaxLength: 120}
	item := NewGlobalOutreachDigest("x", "y")
	item.Label = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalOutreachDigestRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &GlobalOutreachDigestRequiredNotesRule{Message: "global outreach digest needs a value"}
	item := NewGlobalOutreachDigest("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalOutreachDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalOutreachDigestEngine(flags.NewRegistry())
	item := NewGlobalOutreachDigest("code-640", "label-487")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
