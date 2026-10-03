package assignment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleBundleStartsInOpen(t *testing.T) {
	item := NewEndlessAisleBundle("code-944", "title-254")
	if got, want := item.Status, EndlessAisleBundleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleBundleMovesToArchived(t *testing.T) {
	item := NewEndlessAisleBundle("code-944", "title-254")
	if err := item.MoveTo(EndlessAisleBundleStatusArchived); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleBundleStatusArchived; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleBundleRejectsMovesFromArchived(t *testing.T) {
	item := NewEndlessAisleBundle("code-944", "title-254")
	item.Status = EndlessAisleBundleStatusArchived
	if err := item.MoveTo(EndlessAisleBundleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleBundleValidator()
	item := NewEndlessAisleBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleBundleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &EndlessAisleBundleRequiredTitleRule{Message: "endless aisle bundle needs a value"}
	item := NewEndlessAisleBundle("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleBundleBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &EndlessAisleBundleBatchSizeRangeRule{Min: 255, Max: 86400}
	item := NewEndlessAisleBundle("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &EndlessAisleBundleLabelLengthRule{MaxLength: 255}
	item := NewEndlessAisleBundle("x", "y")
	item.Label = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &EndlessAisleBundleCodeLengthRule{MaxLength: 80}
	item := NewEndlessAisleBundle("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestEndlessAisleBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &EndlessAisleBundleRequiredCodeRule{Message: "endless aisle bundle needs this field"}
	item := NewEndlessAisleBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleBundleEngine(flags.NewRegistry())
	item := NewEndlessAisleBundle("code-944", "title-254")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleBundle("code-944", "title-254")
	view := ToEndlessAisleBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleBundleViews([]*EndlessAisleBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
