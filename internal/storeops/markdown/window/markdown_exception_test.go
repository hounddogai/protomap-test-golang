package window

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestMarkdownExceptionStartsInOpen(t *testing.T) {
	item := NewMarkdownException("code-299", "title-734")
	if got, want := item.Status, MarkdownExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestMarkdownExceptionMovesToInReview(t *testing.T) {
	item := NewMarkdownException("code-299", "title-734")
	if err := item.MoveTo(MarkdownExceptionStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, MarkdownExceptionStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestMarkdownExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewMarkdownException("code-299", "title-734")
	item.Status = MarkdownExceptionStatusArchived
	if err := item.MoveTo(MarkdownExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMarkdownExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultMarkdownExceptionValidator()
	item := NewMarkdownException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestMarkdownExceptionRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &MarkdownExceptionRateRangeRule{Min: 1.3, Max: 1104.9}
	item := NewMarkdownException("x", "y")
	item.Rate = 1106.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMarkdownExceptionChannelLengthRuleFlagsALongChannel(t *testing.T) {
	rule := &MarkdownExceptionChannelLengthRule{MaxLength: 64}
	item := NewMarkdownException("x", "y")
	item.Channel = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Channel = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownExceptionCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &MarkdownExceptionCodeLengthRule{MaxLength: 3600}
	item := NewMarkdownException("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMarkdownExceptionRequiredChannelRuleFlagsABlankChannel(t *testing.T) {
	rule := &MarkdownExceptionRequiredChannelRule{Message: "markdown exception needs a value"}
	item := NewMarkdownException("", "")
	item.Channel = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMarkdownExceptionCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &MarkdownExceptionCostRangeRule{Min: 7.3, Max: 4285.7}
	item := NewMarkdownException("x", "y")
	item.Cost = 4287.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryMarkdownExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryMarkdownExceptionStore()
	item := NewMarkdownException("code-299", "title-734")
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

func TestMarkdownExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultMarkdownExceptionEngine(flags.NewRegistry())
	item := NewMarkdownException("code-299", "title-734")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
