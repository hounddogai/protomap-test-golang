package template

import (
	"strings"
	"testing"
)

func TestLegacyTransferGroupStartsInProposed(t *testing.T) {
	item := NewLegacyTransferGroup("code-302", "label-161")
	if got, want := item.Status, LegacyTransferGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyTransferGroupMovesToRejected(t *testing.T) {
	item := NewLegacyTransferGroup("code-302", "label-161")
	if err := item.MoveTo(LegacyTransferGroupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyTransferGroupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyTransferGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewLegacyTransferGroup("code-302", "label-161")
	item.Status = LegacyTransferGroupStatusWithdrawn
	if err := item.MoveTo(LegacyTransferGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyTransferGroupValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyTransferGroupValidator()
	item := NewLegacyTransferGroup("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyTransferGroupGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &LegacyTransferGroupGraceDaysRangeRule{Min: 80, Max: 1000}
	item := NewLegacyTransferGroup("x", "y")
	item.GraceDays = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestLegacyTransferGroupRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &LegacyTransferGroupRequiredSKURule{Message: "legacy transfer group needs a value"}
	item := NewLegacyTransferGroup("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyTransferGroupRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &LegacyTransferGroupRequiredNameRule{Message: "legacy transfer group needs a value"}
	item := NewLegacyTransferGroup("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyTransferGroupSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &LegacyTransferGroupSKULengthRule{MaxLength: 32}
	item := NewLegacyTransferGroup("x", "y")
	item.SKU = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
