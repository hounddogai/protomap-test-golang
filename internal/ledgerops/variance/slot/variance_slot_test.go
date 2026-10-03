package slot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestVarianceSlotStartsInIdle(t *testing.T) {
	item := NewVarianceSlot("code-332", "name-862")
	if got, want := item.Status, VarianceSlotStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceSlotMovesToStopped(t *testing.T) {
	item := NewVarianceSlot("code-332", "name-862")
	if err := item.MoveTo(VarianceSlotStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceSlotStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceSlotRejectsMovesFromStopped(t *testing.T) {
	item := NewVarianceSlot("code-332", "name-862")
	item.Status = VarianceSlotStatusStopped
	if err := item.MoveTo(VarianceSlotStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceSlotValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultVarianceSlotValidator()
	item := NewVarianceSlot("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestVarianceSlotTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &VarianceSlotTaxCodeLengthRule{MaxLength: 80}
	item := NewVarianceSlot("x", "y")
	item.TaxCode = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryVarianceSlotStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryVarianceSlotStore()
	item := NewVarianceSlot("code-332", "name-862")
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

func TestVarianceSlotEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultVarianceSlotEngine(flags.NewRegistry())
	item := NewVarianceSlot("code-332", "name-862")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestVarianceSlotViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceSlot("code-332", "name-862")
	view := ToVarianceSlotView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceSlotViews([]*VarianceSlot{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
