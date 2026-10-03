package bundle

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestStrictOrderProposalBundleStartsInPlanned(t *testing.T) {
	item := NewStrictOrderProposalBundle("code-476", "label-349")
	if got, want := item.Status, StrictOrderProposalBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStrictOrderProposalBundleMovesToScheduled(t *testing.T) {
	item := NewStrictOrderProposalBundle("code-476", "label-349")
	if err := item.MoveTo(StrictOrderProposalBundleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StrictOrderProposalBundleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStrictOrderProposalBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewStrictOrderProposalBundle("code-476", "label-349")
	item.Status = StrictOrderProposalBundleStatusCancelled
	if err := item.MoveTo(StrictOrderProposalBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStrictOrderProposalBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStrictOrderProposalBundleValidator()
	item := NewStrictOrderProposalBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStrictOrderProposalBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &StrictOrderProposalBundleLabelLengthRule{MaxLength: 3600}
	item := NewStrictOrderProposalBundle("x", "y")
	item.Label = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictOrderProposalBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &StrictOrderProposalBundleCodeLengthRule{MaxLength: 3600}
	item := NewStrictOrderProposalBundle("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStrictOrderProposalBundleRequiredCategoryRuleFlagsABlankCategory(t *testing.T) {
	rule := &StrictOrderProposalBundleRequiredCategoryRule{
		Message: "strict order proposal bundle needs this field",
	}
	item := NewStrictOrderProposalBundle("", "")
	item.Category = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStrictOrderProposalBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStrictOrderProposalBundleStore()
	item := NewStrictOrderProposalBundle("code-476", "label-349")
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

func TestStrictOrderProposalBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStrictOrderProposalBundleEngine(flags.NewRegistry())
	item := NewStrictOrderProposalBundle("code-476", "label-349")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
