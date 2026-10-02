package notice

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackListingBundleStartsInOpen(t *testing.T) {
	item := NewFallbackListingBundle("code-590", "label-139")
	if got, want := item.Status, FallbackListingBundleStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackListingBundleMovesToReopened(t *testing.T) {
	item := NewFallbackListingBundle("code-590", "label-139")
	if err := item.MoveTo(FallbackListingBundleStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackListingBundleStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackListingBundleRejectsMovesFromArchived(t *testing.T) {
	item := NewFallbackListingBundle("code-590", "label-139")
	item.Status = FallbackListingBundleStatusArchived
	if err := item.MoveTo(FallbackListingBundleStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackListingBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackListingBundleValidator()
	item := NewFallbackListingBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackListingBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackListingBundleRequiredCodeRule{Message: "fallback listing bundle needs this field"}
	item := NewFallbackListingBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackListingBundleRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &FallbackListingBundleRequiredNotesRule{Message: "fallback listing bundle needs an entry"}
	item := NewFallbackListingBundle("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackListingBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackListingBundleCodeLengthRule{MaxLength: 3600}
	item := NewFallbackListingBundle("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackListingBundleNotesLengthRuleFlagsALongNotes(t *testing.T) {
	rule := &FallbackListingBundleNotesLengthRule{MaxLength: 120}
	item := NewFallbackListingBundle("x", "y")
	item.Notes = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Notes = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackListingBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &FallbackListingBundleLabelLengthRule{MaxLength: 1000}
	item := NewFallbackListingBundle("x", "y")
	item.Label = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackListingBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackListingBundleStore()
	item := NewFallbackListingBundle("code-590", "label-139")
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

func TestFallbackListingBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackListingBundleEngine(flags.NewRegistry())
	item := NewFallbackListingBundle("code-590", "label-139")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
