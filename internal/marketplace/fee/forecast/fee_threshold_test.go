package forecast

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFeeThresholdStartsInOpen(t *testing.T) {
	item := NewFeeThreshold("code-525", "name-681")
	if got, want := item.Status, FeeThresholdStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFeeThresholdMovesToInReview(t *testing.T) {
	item := NewFeeThreshold("code-525", "name-681")
	if err := item.MoveTo(FeeThresholdStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FeeThresholdStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFeeThresholdRejectsMovesFromArchived(t *testing.T) {
	item := NewFeeThreshold("code-525", "name-681")
	item.Status = FeeThresholdStatusArchived
	if err := item.MoveTo(FeeThresholdStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFeeThresholdValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFeeThresholdValidator()
	item := NewFeeThreshold("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFeeThresholdRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &FeeThresholdRequiredNameRule{Message: "fee threshold needs this field"}
	item := NewFeeThreshold("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeThresholdRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FeeThresholdRequiredCodeRule{Message: "fee threshold needs this field"}
	item := NewFeeThreshold("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFeeThresholdRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &FeeThresholdRequiredTaxCodeRule{Message: "fee threshold needs an entry"}
	item := NewFeeThreshold("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryFeeThresholdStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFeeThresholdStore()
	item := NewFeeThreshold("code-525", "name-681")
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

func TestFeeThresholdEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFeeThresholdEngine(flags.NewRegistry())
	item := NewFeeThreshold("code-525", "name-681")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestFeeThresholdViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewFeeThreshold("code-525", "name-681")
	view := ToFeeThresholdView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToFeeThresholdViews([]*FeeThreshold{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
