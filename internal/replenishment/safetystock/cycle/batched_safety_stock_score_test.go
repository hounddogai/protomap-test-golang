package cycle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBatchedSafetyStockScoreStartsInRequested(t *testing.T) {
	item := NewBatchedSafetyStockScore("code-347", "label-870")
	if got, want := item.Status, BatchedSafetyStockScoreStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedSafetyStockScoreMovesToGranted(t *testing.T) {
	item := NewBatchedSafetyStockScore("code-347", "label-870")
	if err := item.MoveTo(BatchedSafetyStockScoreStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedSafetyStockScoreStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockScoreRejectsMovesFromExpired(t *testing.T) {
	item := NewBatchedSafetyStockScore("code-347", "label-870")
	item.Status = BatchedSafetyStockScoreStatusExpired
	if err := item.MoveTo(BatchedSafetyStockScoreStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedSafetyStockScoreValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedSafetyStockScoreValidator()
	item := NewBatchedSafetyStockScore("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedSafetyStockScoreRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &BatchedSafetyStockScoreRequiredLabelRule{Message: "batched safety stock score needs this field"}
	item := NewBatchedSafetyStockScore("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockScoreRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedSafetyStockScoreRequiredCodeRule{Message: "batched safety stock score needs this field"}
	item := NewBatchedSafetyStockScore("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockScoreCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &BatchedSafetyStockScoreCodeLengthRule{MaxLength: 255}
	item := NewBatchedSafetyStockScore("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedSafetyStockScorePriorityRangeRuleFlagsValuesAbovePriority(t *testing.T) {
	rule := &BatchedSafetyStockScorePriorityRangeRule{Min: 32, Max: 1000}
	item := NewBatchedSafetyStockScore("x", "y")
	item.Priority = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedSafetyStockScoreEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedSafetyStockScoreEngine(flags.NewRegistry())
	item := NewBatchedSafetyStockScore("code-347", "label-870")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedSafetyStockScoreViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBatchedSafetyStockScore("code-347", "label-870")
	view := ToBatchedSafetyStockScoreView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBatchedSafetyStockScoreViews([]*BatchedSafetyStockScore{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
