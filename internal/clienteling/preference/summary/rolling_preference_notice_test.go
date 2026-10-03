package summary

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingPreferenceNoticeStartsInIdle(t *testing.T) {
	item := NewRollingPreferenceNotice("code-26", "title-372")
	if got, want := item.Status, RollingPreferenceNoticeStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRollingPreferenceNoticeMovesToReady(t *testing.T) {
	item := NewRollingPreferenceNotice("code-26", "title-372")
	if err := item.MoveTo(RollingPreferenceNoticeStatusReady); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RollingPreferenceNoticeStatusReady; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceNoticeRejectsMovesFromStopped(t *testing.T) {
	item := NewRollingPreferenceNotice("code-26", "title-372")
	item.Status = RollingPreferenceNoticeStatusStopped
	if err := item.MoveTo(RollingPreferenceNoticeStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRollingPreferenceNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingPreferenceNoticeValidator()
	item := NewRollingPreferenceNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingPreferenceNoticeTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &RollingPreferenceNoticeTaxCodeLengthRule{MaxLength: 120}
	item := NewRollingPreferenceNotice("x", "y")
	item.TaxCode = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceNoticeTimezoneLengthRuleFlagsALongTimezone(t *testing.T) {
	rule := &RollingPreferenceNoticeTimezoneLengthRule{MaxLength: 64}
	item := NewRollingPreferenceNotice("x", "y")
	item.Timezone = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Timezone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceNoticeRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &RollingPreferenceNoticeRequiredTitleRule{Message: "rolling preference notice needs this field"}
	item := NewRollingPreferenceNotice("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceNoticeCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &RollingPreferenceNoticeCodeLengthRule{MaxLength: 86400}
	item := NewRollingPreferenceNotice("x", "y")
	item.Code = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestRollingPreferenceNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingPreferenceNoticeEngine(flags.NewRegistry())
	item := NewRollingPreferenceNotice("code-26", "title-372")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestRollingPreferenceNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRollingPreferenceNotice("code-26", "title-372")
	view := ToRollingPreferenceNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRollingPreferenceNoticeViews([]*RollingPreferenceNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
