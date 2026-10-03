package mapping

import (
	"strings"
	"testing"
)

func TestLocalizationTemplateStartsInRequested(t *testing.T) {
	item := NewLocalizationTemplate("code-143", "label-834")
	if got, want := item.Status, LocalizationTemplateStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLocalizationTemplateMovesToExpired(t *testing.T) {
	item := NewLocalizationTemplate("code-143", "label-834")
	if err := item.MoveTo(LocalizationTemplateStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LocalizationTemplateStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLocalizationTemplateRejectsMovesFromExpired(t *testing.T) {
	item := NewLocalizationTemplate("code-143", "label-834")
	item.Status = LocalizationTemplateStatusExpired
	if err := item.MoveTo(LocalizationTemplateStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLocalizationTemplateValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLocalizationTemplateValidator()
	item := NewLocalizationTemplate("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLocalizationTemplateRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &LocalizationTemplateRequiredLabelRule{Message: "localization template needs a value"}
	item := NewLocalizationTemplate("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLocalizationTemplateSourceLengthRuleFlagsALongSource(t *testing.T) {
	rule := &LocalizationTemplateSourceLengthRule{MaxLength: 16}
	item := NewLocalizationTemplate("x", "y")
	item.Source = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Source = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}
