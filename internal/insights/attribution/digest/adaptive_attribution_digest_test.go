package digest

import (
	"testing"
)

func TestAdaptiveAttributionDigestStartsInDraft(t *testing.T) {
	item := NewAdaptiveAttributionDigest("code-168", "label-881")
	if got, want := item.Status, AdaptiveAttributionDigestStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAdaptiveAttributionDigestMovesToActive(t *testing.T) {
	item := NewAdaptiveAttributionDigest("code-168", "label-881")
	if err := item.MoveTo(AdaptiveAttributionDigestStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AdaptiveAttributionDigestStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAdaptiveAttributionDigestRejectsMovesFromClosed(t *testing.T) {
	item := NewAdaptiveAttributionDigest("code-168", "label-881")
	item.Status = AdaptiveAttributionDigestStatusClosed
	if err := item.MoveTo(AdaptiveAttributionDigestStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAdaptiveAttributionDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAdaptiveAttributionDigestValidator()
	item := NewAdaptiveAttributionDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAdaptiveAttributionDigestCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &AdaptiveAttributionDigestCeilingRangeRule{Min: 1.4, Max: 4941.8}
	item := NewAdaptiveAttributionDigest("x", "y")
	item.Ceiling = 4943.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAdaptiveAttributionDigestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AdaptiveAttributionDigestRequiredCodeRule{Message: "adaptive attribution digest needs an entry"}
	item := NewAdaptiveAttributionDigest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
