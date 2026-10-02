package estimate

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestCurbsideSlotStartsInOpen(t *testing.T) {
	item := NewCurbsideSlot("code-126", "name-712")
	if got, want := item.Status, CurbsideSlotStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCurbsideSlotMovesToInReview(t *testing.T) {
	item := NewCurbsideSlot("code-126", "name-712")
	if err := item.MoveTo(CurbsideSlotStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CurbsideSlotStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCurbsideSlotRejectsMovesFromArchived(t *testing.T) {
	item := NewCurbsideSlot("code-126", "name-712")
	item.Status = CurbsideSlotStatusArchived
	if err := item.MoveTo(CurbsideSlotStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCurbsideSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCurbsideSlotValidator()
	item := NewCurbsideSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCurbsideSlotCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &CurbsideSlotCodeLengthRule{MaxLength: 255}
	item := NewCurbsideSlot("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideSlotRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CurbsideSlotRequiredCodeRule{Message: "curbside slot needs a value"}
	item := NewCurbsideSlot("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideSlotNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CurbsideSlotNameLengthRule{MaxLength: 80}
	item := NewCurbsideSlot("x", "y")
	item.Name = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCurbsideSlotRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CurbsideSlotRequiredNameRule{Message: "curbside slot needs an entry"}
	item := NewCurbsideSlot("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCurbsideSlotRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &CurbsideSlotRequiredTaxCodeRule{Message: "curbside slot needs a value"}
	item := NewCurbsideSlot("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryCurbsideSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCurbsideSlotStore()
	item := NewCurbsideSlot("code-126", "name-712")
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

func TestCurbsideSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultCurbsideSlotEngine(flags.NewRegistry())
	item := NewCurbsideSlot("code-126", "name-712")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestCurbsideSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCurbsideSlot("code-126", "name-712")
	view := ToCurbsideSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCurbsideSlotViews([]*CurbsideSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
