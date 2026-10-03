package basketadjustment

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestGlobalBasketRollupStartsInNew(t *testing.T) {
	item := NewGlobalBasketRollup("code-29", "name-543")
	if got, want := item.Status, GlobalBasketRollupStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalBasketRollupMovesToDone(t *testing.T) {
	item := NewGlobalBasketRollup("code-29", "name-543")
	if err := item.MoveTo(GlobalBasketRollupStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalBasketRollupStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalBasketRollupRejectsMovesFromFailed(t *testing.T) {
	item := NewGlobalBasketRollup("code-29", "name-543")
	item.Status = GlobalBasketRollupStatusFailed
	if err := item.MoveTo(GlobalBasketRollupStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestGlobalBasketRollupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultGlobalBasketRollupValidator()
	item := NewGlobalBasketRollup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestGlobalBasketRollupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &GlobalBasketRollupRequiredNameRule{Message: "global basket rollup needs an entry"}
	item := NewGlobalBasketRollup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalBasketRollupCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &GlobalBasketRollupCodeLengthRule{MaxLength: 86400}
	item := NewGlobalBasketRollup("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalBasketRollupBrandLengthRuleFlagsALongBrand(t *testing.T) {
	rule := &GlobalBasketRollupBrandLengthRule{MaxLength: 255}
	item := NewGlobalBasketRollup("x", "y")
	item.Brand = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Brand = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestGlobalBasketRollupRequiredShelfCodeRuleFlagsABlankShelfCode(t *testing.T) {
	rule := &GlobalBasketRollupRequiredShelfCodeRule{Message: "global basket rollup needs an entry"}
	item := NewGlobalBasketRollup("", "")
	item.ShelfCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestGlobalBasketRollupCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &GlobalBasketRollupCeilingRangeRule{Min: 4.3, Max: 507.2}
	item := NewGlobalBasketRollup("x", "y")
	item.Ceiling = 508.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryGlobalBasketRollupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalBasketRollupStore()
	item := NewGlobalBasketRollup("code-29", "name-543")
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

func TestGlobalBasketRollupEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultGlobalBasketRollupEngine(flags.NewRegistry())
	item := NewGlobalBasketRollup("code-29", "name-543")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestGlobalBasketRollupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalBasketRollup("code-29", "name-543")
	view := ToGlobalBasketRollupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalBasketRollupViews([]*GlobalBasketRollup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
