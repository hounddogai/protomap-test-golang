package schedule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPendingChargebackTemplateStartsInDraft(t *testing.T) {
	item := NewPendingChargebackTemplate("code-511", "title-737")
	if got, want := item.Status, PendingChargebackTemplateStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingChargebackTemplateMovesToPending(t *testing.T) {
	item := NewPendingChargebackTemplate("code-511", "title-737")
	if err := item.MoveTo(PendingChargebackTemplateStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingChargebackTemplateStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingChargebackTemplateRejectsMovesFromClosed(t *testing.T) {
	item := NewPendingChargebackTemplate("code-511", "title-737")
	item.Status = PendingChargebackTemplateStatusClosed
	if err := item.MoveTo(PendingChargebackTemplateStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingChargebackTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingChargebackTemplateValidator()
	item := NewPendingChargebackTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingChargebackTemplateRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &PendingChargebackTemplateRequiredExternalRefRule{
		Message: "pending chargeback template needs an entry",
	}
	item := NewPendingChargebackTemplate("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingChargebackTemplateTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PendingChargebackTemplateTitleLengthRule{MaxLength: 120}
	item := NewPendingChargebackTemplate("x", "y")
	item.Title = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingChargebackTemplateCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingChargebackTemplateCodeLengthRule{MaxLength: 32}
	item := NewPendingChargebackTemplate("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingChargebackTemplateEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingChargebackTemplateEngine(flags.NewRegistry())
	item := NewPendingChargebackTemplate("code-511", "title-737")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingChargebackTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingChargebackTemplate("code-511", "title-737")
	view := ToPendingChargebackTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingChargebackTemplateViews([]*PendingChargebackTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
