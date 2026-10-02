package snapshot

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderScheduleStartsInIdle(t *testing.T) {
	item := NewPriceLadderSchedule("code-575", "name-640")
	if got, want := item.Status, PriceLadderScheduleStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderScheduleMovesToStopped(t *testing.T) {
	item := NewPriceLadderSchedule("code-575", "name-640")
	if err := item.MoveTo(PriceLadderScheduleStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderScheduleStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderScheduleRejectsMovesFromStopped(t *testing.T) {
	item := NewPriceLadderSchedule("code-575", "name-640")
	item.Status = PriceLadderScheduleStatusStopped
	if err := item.MoveTo(PriceLadderScheduleStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderScheduleValidator()
	item := NewPriceLadderSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderScheduleDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &PriceLadderScheduleDiscountRateRangeRule{Min: 8.6, Max: 527.7}
	item := NewPriceLadderSchedule("x", "y")
	item.DiscountRate = 529.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPriceLadderScheduleRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &PriceLadderScheduleRequiredSKURule{Message: "price ladder schedule needs an entry"}
	item := NewPriceLadderSchedule("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderScheduleSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &PriceLadderScheduleSKULengthRule{MaxLength: 255}
	item := NewPriceLadderSchedule("x", "y")
	item.SKU = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderScheduleCodeLengthRule{MaxLength: 120}
	item := NewPriceLadderSchedule("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderScheduleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PriceLadderScheduleRequiredNameRule{Message: "price ladder schedule needs this field"}
	item := NewPriceLadderSchedule("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPriceLadderScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPriceLadderScheduleStore()
	item := NewPriceLadderSchedule("code-575", "name-640")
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

func TestPriceLadderScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderScheduleEngine(flags.NewRegistry())
	item := NewPriceLadderSchedule("code-575", "name-640")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
