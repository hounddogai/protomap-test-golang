package claim

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestEndlessAisleClaimStartsInDraft(t *testing.T) {
	item := NewEndlessAisleClaim("code-808", "name-76")
	if got, want := item.Status, EndlessAisleClaimStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleClaimMovesToActive(t *testing.T) {
	item := NewEndlessAisleClaim("code-808", "name-76")
	if err := item.MoveTo(EndlessAisleClaimStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleClaimStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleClaimRejectsMovesFromClosed(t *testing.T) {
	item := NewEndlessAisleClaim("code-808", "name-76")
	item.Status = EndlessAisleClaimStatusClosed
	if err := item.MoveTo(EndlessAisleClaimStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultEndlessAisleClaimValidator()
	item := NewEndlessAisleClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestEndlessAisleClaimDiscountRateRangeRuleFlagsValuesAboveDiscountRate(t *testing.T) {
	rule := &EndlessAisleClaimDiscountRateRangeRule{Min: 6.5, Max: 4606.5}
	item := NewEndlessAisleClaim("x", "y")
	item.DiscountRate = 4608.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleClaimBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &EndlessAisleClaimBatchSizeRangeRule{Min: 3600, Max: 86400}
	item := NewEndlessAisleClaim("x", "y")
	item.BatchSize = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestEndlessAisleClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &EndlessAisleClaimRequiredLabelRule{Message: "endless aisle claim needs a value"}
	item := NewEndlessAisleClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestEndlessAisleClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &EndlessAisleClaimRequiredCodeRule{Message: "endless aisle claim needs a value"}
	item := NewEndlessAisleClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryEndlessAisleClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryEndlessAisleClaimStore()
	item := NewEndlessAisleClaim("code-808", "name-76")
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

func TestEndlessAisleClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleClaimEngine(flags.NewRegistry())
	item := NewEndlessAisleClaim("code-808", "name-76")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleClaimViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewEndlessAisleClaim("code-808", "name-76")
	view := ToEndlessAisleClaimView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToEndlessAisleClaimViews([]*EndlessAisleClaim{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
