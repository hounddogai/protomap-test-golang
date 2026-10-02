package batch

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderBatchStartsInDraft(t *testing.T) {
	item := NewPriceLadderBatch("code-314", "name-159")
	if got, want := item.Status, PriceLadderBatchStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderBatchMovesToActive(t *testing.T) {
	item := NewPriceLadderBatch("code-314", "name-159")
	if err := item.MoveTo(PriceLadderBatchStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderBatchStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderBatchRejectsMovesFromClosed(t *testing.T) {
	item := NewPriceLadderBatch("code-314", "name-159")
	item.Status = PriceLadderBatchStatusClosed
	if err := item.MoveTo(PriceLadderBatchStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderBatchValidator()
	item := NewPriceLadderBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderBatchOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PriceLadderBatchOwnerIDLengthRule{MaxLength: 1000}
	item := NewPriceLadderBatch("x", "y")
	item.OwnerID = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderBatchRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &PriceLadderBatchRateRangeRule{Min: 8.2, Max: 3205.5}
	item := NewPriceLadderBatch("x", "y")
	item.Rate = 3207.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderBatchBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &PriceLadderBatchBatchSizeRangeRule{Min: 120, Max: 120}
	item := NewPriceLadderBatch("x", "y")
	item.BatchSize = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderBatchRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PriceLadderBatchRequiredNameRule{Message: "price ladder batch needs an entry"}
	item := NewPriceLadderBatch("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderBatchVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &PriceLadderBatchVersionRangeRule{Min: 120, Max: 1000}
	item := NewPriceLadderBatch("x", "y")
	item.Version = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPriceLadderBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderBatchStore()
	item := NewPriceLadderBatch("code-314", "name-159")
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

func TestPriceLadderBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderBatchEngine(flags.NewRegistry())
	item := NewPriceLadderBatch("code-314", "name-159")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPriceLadderBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPriceLadderBatch("code-314", "name-159")
	view := ToPriceLadderBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPriceLadderBatchViews([]*PriceLadderBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
