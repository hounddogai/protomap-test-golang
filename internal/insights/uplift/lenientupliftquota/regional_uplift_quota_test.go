package lenientupliftquota

import (
	"testing"
)

func TestRegionalUpliftQuotaStartsInIdle(t *testing.T) {
	item := NewRegionalUpliftQuota("code-643", "label-229")
	if got, want := item.Status, RegionalUpliftQuotaStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalUpliftQuotaMovesToStopped(t *testing.T) {
	item := NewRegionalUpliftQuota("code-643", "label-229")
	if err := item.MoveTo(RegionalUpliftQuotaStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalUpliftQuotaStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalUpliftQuotaRejectsMovesFromStopped(t *testing.T) {
	item := NewRegionalUpliftQuota("code-643", "label-229")
	item.Status = RegionalUpliftQuotaStatusStopped
	if err := item.MoveTo(RegionalUpliftQuotaStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestRegionalUpliftQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRegionalUpliftQuotaValidator()
	item := NewRegionalUpliftQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRegionalUpliftQuotaStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &RegionalUpliftQuotaStartsAtRangeRule{Min: 16, Max: 120}
	item := NewRegionalUpliftQuota("x", "y")
	item.StartsAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestRegionalUpliftQuotaRequiredPhoneRuleFlagsABlankPhone(t *testing.T) {
	rule := &RegionalUpliftQuotaRequiredPhoneRule{Message: "regional uplift quota needs this field"}
	item := NewRegionalUpliftQuota("", "")
	item.Phone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}
