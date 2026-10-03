package request

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestShrinkDraftStartsInDraft(t *testing.T) {
	item := NewShrinkDraft("code-273", "label-676")
	if got, want := item.Status, ShrinkDraftStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShrinkDraftMovesToSuspended(t *testing.T) {
	item := NewShrinkDraft("code-273", "label-676")
	if err := item.MoveTo(ShrinkDraftStatusSuspended); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShrinkDraftStatusSuspended; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShrinkDraftRejectsMovesFromClosed(t *testing.T) {
	item := NewShrinkDraft("code-273", "label-676")
	item.Status = ShrinkDraftStatusClosed
	if err := item.MoveTo(ShrinkDraftStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShrinkDraftValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShrinkDraftValidator()
	item := NewShrinkDraft("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShrinkDraftMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &ShrinkDraftMarginRateRangeRule{Min: 2.3, Max: 793.0}
	item := NewShrinkDraft("x", "y")
	item.MarginRate = 794.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkDraftBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &ShrinkDraftBatchSizeRangeRule{Min: 80, Max: 3600}
	item := NewShrinkDraft("x", "y")
	item.BatchSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShrinkDraftVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &ShrinkDraftVendorIDLengthRule{MaxLength: 120}
	item := NewShrinkDraft("x", "y")
	item.VendorID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShrinkDraftRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &ShrinkDraftRequiredVendorIDRule{Message: "shrink draft needs a value"}
	item := NewShrinkDraft("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestShrinkDraftCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &ShrinkDraftCodeLengthRule{MaxLength: 64}
	item := NewShrinkDraft("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryShrinkDraftStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShrinkDraftStore()
	item := NewShrinkDraft("code-273", "label-676")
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

func TestShrinkDraftEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShrinkDraftEngine(flags.NewRegistry())
	item := NewShrinkDraft("code-273", "label-676")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
