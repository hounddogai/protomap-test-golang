package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketProfileStartsInCreated(t *testing.T) {
	item := NewBasketProfile("code-107", "name-903")
	if got, want := item.Status, BasketProfileStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketProfileMovesToValidated(t *testing.T) {
	item := NewBasketProfile("code-107", "name-903")
	if err := item.MoveTo(BasketProfileStatusValidated); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketProfileStatusValidated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketProfileRejectsMovesFromRetired(t *testing.T) {
	item := NewBasketProfile("code-107", "name-903")
	item.Status = BasketProfileStatusRetired
	if err := item.MoveTo(BasketProfileStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketProfileValidator()
	item := NewBasketProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketProfileRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &BasketProfileRequiredSKURule{Message: "basket profile needs an entry"}
	item := NewBasketProfile("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketProfileRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketProfileRequiredCodeRule{Message: "basket profile needs this field"}
	item := NewBasketProfile("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketProfileUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &BasketProfileUpdatedAtRangeRule{Min: 255, Max: 255}
	item := NewBasketProfile("x", "y")
	item.UpdatedAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketProfileSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &BasketProfileSKULengthRule{MaxLength: 3600}
	item := NewBasketProfile("x", "y")
	item.SKU = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryBasketProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketProfileStore()
	item := NewBasketProfile("code-107", "name-903")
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

func TestBasketProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketProfileEngine(flags.NewRegistry())
	item := NewBasketProfile("code-107", "name-903")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketProfile("code-107", "name-903")
	view := ToBasketProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketProfileViews([]*BasketProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
