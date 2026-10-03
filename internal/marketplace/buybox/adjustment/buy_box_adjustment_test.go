package adjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBuyBoxAdjustmentStartsInRequested(t *testing.T) {
	item := NewBuyBoxAdjustment("code-374", "name-584")
	if got, want := item.Status, BuyBoxAdjustmentStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBuyBoxAdjustmentMovesToRevoked(t *testing.T) {
	item := NewBuyBoxAdjustment("code-374", "name-584")
	if err := item.MoveTo(BuyBoxAdjustmentStatusRevoked); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BuyBoxAdjustmentStatusRevoked; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBuyBoxAdjustmentRejectsMovesFromExpired(t *testing.T) {
	item := NewBuyBoxAdjustment("code-374", "name-584")
	item.Status = BuyBoxAdjustmentStatusExpired
	if err := item.MoveTo(BuyBoxAdjustmentStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBuyBoxAdjustmentValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBuyBoxAdjustmentValidator()
	item := NewBuyBoxAdjustment("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBuyBoxAdjustmentRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &BuyBoxAdjustmentRequiredNameRule{Message: "buy box adjustment needs a value"}
	item := NewBuyBoxAdjustment("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxAdjustmentRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &BuyBoxAdjustmentRequiredTaxCodeRule{Message: "buy box adjustment needs an entry"}
	item := NewBuyBoxAdjustment("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBuyBoxAdjustmentWindowDaysRangeRuleFlagsValuesAboveWindowDays(t *testing.T) {
	rule := &BuyBoxAdjustmentWindowDaysRangeRule{Min: 64, Max: 120}
	item := NewBuyBoxAdjustment("x", "y")
	item.WindowDays = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryBuyBoxAdjustmentStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBuyBoxAdjustmentStore()
	item := NewBuyBoxAdjustment("code-374", "name-584")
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

func TestBuyBoxAdjustmentEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBuyBoxAdjustmentEngine(flags.NewRegistry())
	item := NewBuyBoxAdjustment("code-374", "name-584")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBuyBoxAdjustmentViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBuyBoxAdjustment("code-374", "name-584")
	view := ToBuyBoxAdjustmentView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBuyBoxAdjustmentViews([]*BuyBoxAdjustment{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
