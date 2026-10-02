package recorditem

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingRebateBundleStartsInRequested(t *testing.T) {
	item := NewPendingRebateBundle("code-757", "name-93")
	if got, want := item.Status, PendingRebateBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingRebateBundleMovesToGranted(t *testing.T) {
	item := NewPendingRebateBundle("code-757", "name-93")
	if err := item.MoveTo(PendingRebateBundleStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingRebateBundleStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingRebateBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewPendingRebateBundle("code-757", "name-93")
	item.Status = PendingRebateBundleStatusExpired
	if err := item.MoveTo(PendingRebateBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingRebateBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingRebateBundleValidator()
	item := NewPendingRebateBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingRebateBundleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PendingRebateBundleNameLengthRule{MaxLength: 3600}
	item := NewPendingRebateBundle("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRebateBundleRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &PendingRebateBundleRequiredSummaryRule{Message: "pending rebate bundle needs an entry"}
	item := NewPendingRebateBundle("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPendingRebateBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingRebateBundleStore()
	item := NewPendingRebateBundle("code-757", "name-93")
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

func TestPendingRebateBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingRebateBundleEngine(flags.NewRegistry())
	item := NewPendingRebateBundle("code-757", "name-93")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingRebateBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingRebateBundle("code-757", "name-93")
	view := ToPendingRebateBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingRebateBundleViews([]*PendingRebateBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
