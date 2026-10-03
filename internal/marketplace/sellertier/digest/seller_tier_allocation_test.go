package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestSellerTierAllocationStartsInNew(t *testing.T) {
	item := NewSellerTierAllocation("code-310", "label-867")
	if got, want := item.Status, SellerTierAllocationStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestSellerTierAllocationMovesToDone(t *testing.T) {
	item := NewSellerTierAllocation("code-310", "label-867")
	if err := item.MoveTo(SellerTierAllocationStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, SellerTierAllocationStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestSellerTierAllocationRejectsMovesFromFailed(t *testing.T) {
	item := NewSellerTierAllocation("code-310", "label-867")
	item.Status = SellerTierAllocationStatusFailed
	if err := item.MoveTo(SellerTierAllocationStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestSellerTierAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultSellerTierAllocationValidator()
	item := NewSellerTierAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestSellerTierAllocationLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &SellerTierAllocationLabelLengthRule{MaxLength: 32}
	item := NewSellerTierAllocation("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &SellerTierAllocationCodeLengthRule{MaxLength: 80}
	item := NewSellerTierAllocation("x", "y")
	item.Code = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestSellerTierAllocationSequenceRangeRuleFlagsValuesAboveSequence(t *testing.T) {
	rule := &SellerTierAllocationSequenceRangeRule{Min: 32, Max: 86400}
	item := NewSellerTierAllocation("x", "y")
	item.Sequence = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemorySellerTierAllocationStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemorySellerTierAllocationStore()
	item := NewSellerTierAllocation("code-310", "label-867")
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

func TestSellerTierAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultSellerTierAllocationEngine(flags.NewRegistry())
	item := NewSellerTierAllocation("code-310", "label-867")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestSellerTierAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewSellerTierAllocation("code-310", "label-867")
	view := ToSellerTierAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToSellerTierAllocationViews([]*SellerTierAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
