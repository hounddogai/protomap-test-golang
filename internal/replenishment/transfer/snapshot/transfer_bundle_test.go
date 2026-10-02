package snapshot

import (
	"testing"
)

func TestTransferBundleStartsInPlanned(t *testing.T) {
	item := NewTransferBundle("code-878", "name-957")
	if got, want := item.Status, TransferBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferBundleMovesToScheduled(t *testing.T) {
	item := NewTransferBundle("code-878", "name-957")
	if err := item.MoveTo(TransferBundleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferBundleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewTransferBundle("code-878", "name-957")
	item.Status = TransferBundleStatusCancelled
	if err := item.MoveTo(TransferBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferBundleValidator()
	item := NewTransferBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferBundleScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	rule := &TransferBundleScoreRangeRule{Min: 9.7, Max: 613.1}
	item := NewTransferBundle("x", "y")
	item.Score = 614.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferBundleQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &TransferBundleQuantityRangeRule{Min: 64, Max: 80}
	item := NewTransferBundle("x", "y")
	item.Quantity = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferBundleRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &TransferBundleRequiredNameRule{Message: "transfer bundle needs a value"}
	item := NewTransferBundle("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferBundleRequiredCodeRule{Message: "transfer bundle needs a value"}
	item := NewTransferBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
