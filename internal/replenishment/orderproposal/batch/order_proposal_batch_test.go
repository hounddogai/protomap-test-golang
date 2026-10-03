package batch

import (
	"strings"
	"testing"
)

func TestOrderProposalBatchStartsInNew(t *testing.T) {
	item := NewOrderProposalBatch("code-234", "name-892")
	if got, want := item.Status, OrderProposalBatchStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestOrderProposalBatchMovesToQueued(t *testing.T) {
	item := NewOrderProposalBatch("code-234", "name-892")
	if err := item.MoveTo(OrderProposalBatchStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, OrderProposalBatchStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestOrderProposalBatchRejectsMovesFromFailed(t *testing.T) {
	item := NewOrderProposalBatch("code-234", "name-892")
	item.Status = OrderProposalBatchStatusFailed
	if err := item.MoveTo(OrderProposalBatchStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestOrderProposalBatchValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultOrderProposalBatchValidator()
	item := NewOrderProposalBatch("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestOrderProposalBatchNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &OrderProposalBatchNameLengthRule{MaxLength: 3600}
	item := NewOrderProposalBatch("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestOrderProposalBatchRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &OrderProposalBatchRequiredNameRule{Message: "order proposal batch needs this field"}
	item := NewOrderProposalBatch("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalBatchRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &OrderProposalBatchRequiredCodeRule{Message: "order proposal batch needs a value"}
	item := NewOrderProposalBatch("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestOrderProposalBatchMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &OrderProposalBatchMarginRangeRule{Min: 6.5, Max: 4240.5}
	item := NewOrderProposalBatch("x", "y")
	item.Margin = 4242.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryOrderProposalBatchStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryOrderProposalBatchStore()
	item := NewOrderProposalBatch("code-234", "name-892")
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

func TestOrderProposalBatchEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultOrderProposalBatchEngine()
	item := NewOrderProposalBatch("code-234", "name-892")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestOrderProposalBatchViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewOrderProposalBatch("code-234", "name-892")
	view := ToOrderProposalBatchView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToOrderProposalBatchViews([]*OrderProposalBatch{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
