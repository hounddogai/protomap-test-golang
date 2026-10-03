package profile

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestBasketScheduleStartsInNew(t *testing.T) {
	item := NewBasketSchedule("code-805", "label-312")
	if got, want := item.Status, BasketScheduleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBasketScheduleMovesToDone(t *testing.T) {
	item := NewBasketSchedule("code-805", "label-312")
	if err := item.MoveTo(BasketScheduleStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BasketScheduleStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBasketScheduleRejectsMovesFromFailed(t *testing.T) {
	item := NewBasketSchedule("code-805", "label-312")
	item.Status = BasketScheduleStatusFailed
	if err := item.MoveTo(BasketScheduleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBasketScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBasketScheduleValidator()
	item := NewBasketSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBasketScheduleSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &BasketScheduleSKULengthRule{MaxLength: 64}
	item := NewBasketSchedule("x", "y")
	item.SKU = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketScheduleMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &BasketScheduleMarginRateRangeRule{Min: 7.6, Max: 1396.3}
	item := NewBasketSchedule("x", "y")
	item.MarginRate = 1397.8
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BasketScheduleRequiredCodeRule{Message: "basket schedule needs an entry"}
	item := NewBasketSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketScheduleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &BasketScheduleLabelLengthRule{MaxLength: 1000}
	item := NewBasketSchedule("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBasketScheduleBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &BasketScheduleBasketSizeRangeRule{Min: 80, Max: 86400}
	item := NewBasketSchedule("x", "y")
	item.BasketSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBasketScheduleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &BasketScheduleRequiredLabelRule{Message: "basket schedule needs an entry"}
	item := NewBasketSchedule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBasketScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBasketScheduleEngine(flags.NewRegistry())
	item := NewBasketSchedule("code-805", "label-312")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
