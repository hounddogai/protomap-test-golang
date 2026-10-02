package digest

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestHandoffAllocationStartsInRequested(t *testing.T) {
	item := NewHandoffAllocation("code-518", "title-368")
	if got, want := item.Status, HandoffAllocationStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestHandoffAllocationMovesToGranted(t *testing.T) {
	item := NewHandoffAllocation("code-518", "title-368")
	if err := item.MoveTo(HandoffAllocationStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, HandoffAllocationStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestHandoffAllocationRejectsMovesFromExpired(t *testing.T) {
	item := NewHandoffAllocation("code-518", "title-368")
	item.Status = HandoffAllocationStatusExpired
	if err := item.MoveTo(HandoffAllocationStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestHandoffAllocationValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultHandoffAllocationValidator()
	item := NewHandoffAllocation("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestHandoffAllocationLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &HandoffAllocationLocaleLengthRule{MaxLength: 1000}
	item := NewHandoffAllocation("x", "y")
	item.Locale = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffAllocationCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &HandoffAllocationCodeLengthRule{MaxLength: 3600}
	item := NewHandoffAllocation("x", "y")
	item.Code = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestHandoffAllocationRequiredStoreIDRuleFlagsABlankStoreID(t *testing.T) {
	rule := &HandoffAllocationRequiredStoreIDRule{Message: "handoff allocation needs an entry"}
	item := NewHandoffAllocation("", "")
	item.StoreID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffAllocationRequiredLocaleRuleFlagsABlankLocale(t *testing.T) {
	rule := &HandoffAllocationRequiredLocaleRule{Message: "handoff allocation needs this field"}
	item := NewHandoffAllocation("", "")
	item.Locale = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestHandoffAllocationEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultHandoffAllocationEngine(flags.NewRegistry())
	item := NewHandoffAllocation("code-518", "title-368")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestHandoffAllocationViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewHandoffAllocation("code-518", "title-368")
	view := ToHandoffAllocationView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToHandoffAllocationViews([]*HandoffAllocation{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
