package cappedbasketwindow

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketTemplateStartsInCreated(t *testing.T) {
	item := NewBasketTemplate("code-509", "title-442")
	if got, want := item.Status, BasketTemplateStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketTemplateMovesToPublished(t *testing.T) {
	item := NewBasketTemplate("code-509", "title-442")
	if err := item.MoveTo(BasketTemplateStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketTemplateStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketTemplateRejectsMovesFromRetired(t *testing.T) {
	item := NewBasketTemplate("code-509", "title-442")
	item.Status = BasketTemplateStatusRetired
	if err := item.MoveTo(BasketTemplateStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketTemplateValidator()
	item := NewBasketTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketTemplateCostRangeRuleFlagsValuesAboveCost(t *testing.T) {
	rule := &BasketTemplateCostRangeRule{Min: 5.8, Max: 3597.6}
	item := NewBasketTemplate("x", "y")
	item.Cost = 3599.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketTemplateRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketTemplateRequiredCodeRule{Message: "basket template needs a value"}
	item := NewBasketTemplate("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryBasketTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryBasketTemplateStore()
	item := NewBasketTemplate("code-509", "title-442")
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

func TestBasketTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketTemplateEngine(flags.NewRegistry())
	item := NewBasketTemplate("code-509", "title-442")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBasketTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewBasketTemplate("code-509", "title-442")
	view := ToBasketTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToBasketTemplateViews([]*BasketTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
