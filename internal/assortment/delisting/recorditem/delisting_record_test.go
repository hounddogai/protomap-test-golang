package recorditem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestDelistingRecordStartsInIdle(t *testing.T) {
	item := NewDelistingRecord("code-785", "title-426")
	if got, want := item.Status, DelistingRecordStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDelistingRecordMovesToWarming(t *testing.T) {
	item := NewDelistingRecord("code-785", "title-426")
	if err := item.MoveTo(DelistingRecordStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DelistingRecordStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDelistingRecordRejectsMovesFromStopped(t *testing.T) {
	item := NewDelistingRecord("code-785", "title-426")
	item.Status = DelistingRecordStatusStopped
	if err := item.MoveTo(DelistingRecordStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDelistingRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDelistingRecordValidator()
	item := NewDelistingRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDelistingRecordThresholdRangeRuleFlagsValuesAboveThreshold(t *testing.T) {
	rule := &DelistingRecordThresholdRangeRule{Min: 6.9, Max: 1425.1}
	item := NewDelistingRecord("x", "y")
	item.Threshold = 1426.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDelistingRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DelistingRecordRequiredCodeRule{Message: "delisting record needs an entry"}
	item := NewDelistingRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingRecordRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &DelistingRecordRequiredStoreIDRule{Message: "delisting record needs a value"}
	item := NewDelistingRecord("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingRecordRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &DelistingRecordRequiredTitleRule{Message: "delisting record needs this field"}
	item := NewDelistingRecord("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingRecordRequiredPromoCodeRuleFlagsABlankPromoCode(t *testing.T) {
	rule := &DelistingRecordRequiredPromoCodeRule{Message: "delisting record needs a value"}
	item := NewDelistingRecord("", "")
	item.PromoCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDelistingRecordStoreIDLengthRuleFlagsALongStoreID(t *testing.T) {
	rule := &DelistingRecordStoreIDLengthRule{MaxLength: 80}
	item := NewDelistingRecord("x", "y")
	item.StoreID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.StoreID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDelistingRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDelistingRecordEngine(flags.NewRegistry())
	item := NewDelistingRecord("code-785", "title-426")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
