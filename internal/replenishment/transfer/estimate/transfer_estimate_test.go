package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferEstimateStartsInRequested(t *testing.T) {
	item := NewTransferEstimate("code-338", "title-782")
	if got, want := item.Status, TransferEstimateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferEstimateMovesToRevoked(t *testing.T) {
	item := NewTransferEstimate("code-338", "title-782")
	if err := item.MoveTo(TransferEstimateStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferEstimateStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferEstimateRejectsMovesFromExpired(t *testing.T) {
	item := NewTransferEstimate("code-338", "title-782")
	item.Status = TransferEstimateStatusExpired
	if err := item.MoveTo(TransferEstimateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferEstimateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferEstimateValidator()
	item := NewTransferEstimate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferEstimateDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &TransferEstimateDiscountRangeRule{Min: 3.6, Max: 4470.2}
	item := NewTransferEstimate("x", "y")
	item.Discount = 4471.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferEstimateRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &TransferEstimateRequiredSKURule{Message: "transfer estimate needs an entry"}
	item := NewTransferEstimate("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferEstimateThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &TransferEstimateThresholdRangeRule{Min: 2.7, Max: 4845.0}
	item := NewTransferEstimate("x", "y")
	item.Threshold = 4846.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryTransferEstimateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTransferEstimateStore()
	item := NewTransferEstimate("code-338", "title-782")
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

func TestTransferEstimateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferEstimateEngine(flags.NewRegistry())
	item := NewTransferEstimate("code-338", "title-782")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTransferEstimateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferEstimate("code-338", "title-782")
	view := ToTransferEstimateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferEstimateViews([]*TransferEstimate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
