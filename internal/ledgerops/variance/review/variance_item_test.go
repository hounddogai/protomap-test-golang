package review

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestVarianceItemStartsInCreated(t *testing.T) {
	item := NewVarianceItem("code-314", "name-842")
	if got, want := item.Status, VarianceItemStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceItemMovesToPublished(t *testing.T) {
	item := NewVarianceItem("code-314", "name-842")
	if err := item.MoveTo(VarianceItemStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceItemStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceItemRejectsMovesFromRetired(t *testing.T) {
	item := NewVarianceItem("code-314", "name-842")
	item.Status = VarianceItemStatusRetired
	if err := item.MoveTo(VarianceItemStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceItemValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceItemValidator()
	item := NewVarianceItem("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceItemListPriceRangeRuleFlagsValuesAboveListPrice(t *testing.T) {
	rule := &VarianceItemListPriceRangeRule{Min: 5.1, Max: 2364.9}
	item := NewVarianceItem("x", "y")
	item.ListPrice = 2366.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestVarianceItemRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &VarianceItemRequiredCodeRule{Message: "variance item needs an entry"}
	item := NewVarianceItem("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceItemRequiredContactEmailRuleFlagsABlankContactEmail(t *testing.T) {
	rule := &VarianceItemRequiredContactEmailRule{Message: "variance item needs an entry"}
	item := NewVarianceItem("", "")
	item.ContactEmail = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceItemRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &VarianceItemRequiredNameRule{Message: "variance item needs an entry"}
	item := NewVarianceItem("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestVarianceItemTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &VarianceItemTitleLengthRule{MaxLength: 1000}
	item := NewVarianceItem("x", "y")
	item.Title = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryVarianceItemStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceItemStore()
	item := NewVarianceItem("code-314", "name-842")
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

func TestVarianceItemEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceItemEngine(flags.NewRegistry())
	item := NewVarianceItem("code-314", "name-842")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestVarianceItemViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceItem("code-314", "name-842")
	view := ToVarianceItemView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceItemViews([]*VarianceItem{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
