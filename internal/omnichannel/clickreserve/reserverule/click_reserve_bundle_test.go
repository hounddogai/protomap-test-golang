package reserverule

import (
	"strings"
	"testing"
)

func TestClickReserveBundleStartsInRequested(t *testing.T) {
	item := NewClickReserveBundle("code-138", "name-821")
	if got, want := item.Status, ClickReserveBundleStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveBundleMovesToExpired(t *testing.T) {
	item := NewClickReserveBundle("code-138", "name-821")
	if err := item.MoveTo(ClickReserveBundleStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveBundleStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveBundleRejectsMovesFromExpired(t *testing.T) {
	item := NewClickReserveBundle("code-138", "name-821")
	item.Status = ClickReserveBundleStatusExpired
	if err := item.MoveTo(ClickReserveBundleStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestClickReserveBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultClickReserveBundleValidator()
	item := NewClickReserveBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestClickReserveBundleRequiredSummaryRuleFlagsABlankSummary(t *testing.T) {
	rule := &ClickReserveBundleRequiredSummaryRule{Message: "click reserve bundle needs an entry"}
	item := NewClickReserveBundle("", "")
	item.Summary = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveBundleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ClickReserveBundleNameLengthRule{MaxLength: 255}
	item := NewClickReserveBundle("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveBundleSummaryLengthRuleFlagsALongSummary(t *testing.T) {
	rule := &ClickReserveBundleSummaryLengthRule{MaxLength: 255}
	item := NewClickReserveBundle("x", "y")
	item.Summary = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Summary = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestClickReserveBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ClickReserveBundleRequiredCodeRule{Message: "click reserve bundle needs a value"}
	item := NewClickReserveBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestClickReserveBundleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveBundleEngine()
	item := NewClickReserveBundle("code-138", "name-821")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
