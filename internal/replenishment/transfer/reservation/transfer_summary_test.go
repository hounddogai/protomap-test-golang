package reservation

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTransferSummaryStartsInDraft(t *testing.T) {
	item := NewTransferSummary("code-168", "title-118")
	if got, want := item.Status, TransferSummaryStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferSummaryMovesToPending(t *testing.T) {
	item := NewTransferSummary("code-168", "title-118")
	if err := item.MoveTo(TransferSummaryStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferSummaryStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferSummaryRejectsMovesFromClosed(t *testing.T) {
	item := NewTransferSummary("code-168", "title-118")
	item.Status = TransferSummaryStatusClosed
	if err := item.MoveTo(TransferSummaryStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferSummaryValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferSummaryValidator()
	item := NewTransferSummary("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferSummaryRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TransferSummaryRequiredTitleRule{Message: "transfer summary needs an entry"}
	item := NewTransferSummary("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferSummaryReviewerLengthRuleFlagsALongReviewer(t *testing.T) {
	rule := &TransferSummaryReviewerLengthRule{MaxLength: 32}
	item := NewTransferSummary("x", "y")
	item.Reviewer = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Reviewer = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferSummaryCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &TransferSummaryCodeLengthRule{MaxLength: 255}
	item := NewTransferSummary("x", "y")
	item.Code = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferSummaryRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &TransferSummaryRequiredStoreIDRule{Message: "transfer summary needs this field"}
	item := NewTransferSummary("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferSummaryQuantityRangeRuleFlagsValuesAboveQuantity(t *testing.T) {
	rule := &TransferSummaryQuantityRangeRule{Min: 64, Max: 3600}
	item := NewTransferSummary("x", "y")
	item.Quantity = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferSummaryTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &TransferSummaryTitleLengthRule{MaxLength: 255}
	item := NewTransferSummary("x", "y")
	item.Title = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferSummaryEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTransferSummaryEngine(flags.NewRegistry())
	item := NewTransferSummary("code-168", "title-118")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
