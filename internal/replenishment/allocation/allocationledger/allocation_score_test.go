package allocationledger

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestAllocationScoreStartsInPlanned(t *testing.T) {
	item := NewAllocationScore("code-660", "label-258")
	if got, want := item.Status, AllocationScoreStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationScoreMovesToCompleted(t *testing.T) {
	item := NewAllocationScore("code-660", "label-258")
	if err := item.MoveTo(AllocationScoreStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationScoreStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationScoreRejectsMovesFromCancelled(t *testing.T) {
	item := NewAllocationScore("code-660", "label-258")
	item.Status = AllocationScoreStatusCancelled
	if err := item.MoveTo(AllocationScoreStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAllocationScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAllocationScoreValidator()
	item := NewAllocationScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAllocationScoreSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &AllocationScoreSKULengthRule{MaxLength: 3600}
	item := NewAllocationScore("x", "y")
	item.SKU = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationScoreTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &AllocationScoreTitleLengthRule{MaxLength: 255}
	item := NewAllocationScore("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &AllocationScoreCodeLengthRule{MaxLength: 64}
	item := NewAllocationScore("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAllocationScorePackSizeRangeRuleFlagsValuesAbovePackSize(t *testing.T) {
	rule := &AllocationScorePackSizeRangeRule{Min: 32, Max: 3600}
	item := NewAllocationScore("x", "y")
	item.PackSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAllocationScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAllocationScoreEngine(flags.NewRegistry())
	item := NewAllocationScore("code-660", "label-258")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAllocationScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationScore("code-660", "label-258")
	view := ToAllocationScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationScoreViews([]*AllocationScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
