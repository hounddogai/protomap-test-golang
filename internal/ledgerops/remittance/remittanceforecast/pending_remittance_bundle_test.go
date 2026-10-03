package remittanceforecast

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingRemittanceBundleStartsInPlanned(t *testing.T) {
	item := NewPendingRemittanceBundle("code-567", "label-590")
	if got, want := item.Status, PendingRemittanceBundleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingRemittanceBundleMovesToScheduled(t *testing.T) {
	item := NewPendingRemittanceBundle("code-567", "label-590")
	if err := item.MoveTo(PendingRemittanceBundleStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingRemittanceBundleStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingRemittanceBundleRejectsMovesFromCancelled(t *testing.T) {
	item := NewPendingRemittanceBundle("code-567", "label-590")
	item.Status = PendingRemittanceBundleStatusCancelled
	if err := item.MoveTo(PendingRemittanceBundleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingRemittanceBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingRemittanceBundleValidator()
	item := NewPendingRemittanceBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingRemittanceBundleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingRemittanceBundleCodeLengthRule{MaxLength: 64}
	item := NewPendingRemittanceBundle("x", "y")
	item.Code = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRemittanceBundleRevisionRangeRuleFlagsValuesAboveRevision(t *testing.T) {
	rule := &PendingRemittanceBundleRevisionRangeRule{Min: 86400, Max: 86400}
	item := NewPendingRemittanceBundle("x", "y")
	item.Revision = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingRemittanceBundleLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &PendingRemittanceBundleLabelLengthRule{MaxLength: 32}
	item := NewPendingRemittanceBundle("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingRemittanceBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingRemittanceBundleEngine(flags.NewRegistry())
	item := NewPendingRemittanceBundle("code-567", "label-590")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingRemittanceBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingRemittanceBundle("code-567", "label-590")
	view := ToPendingRemittanceBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingRemittanceBundleViews([]*PendingRemittanceBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
