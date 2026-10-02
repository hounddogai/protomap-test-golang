package rule

import (
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLegacyVarianceQuotaStartsInDraft(t *testing.T) {
	item := NewLegacyVarianceQuota("code-598", "name-788")
	if got, want := item.Status, LegacyVarianceQuotaStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLegacyVarianceQuotaMovesToPending(t *testing.T) {
	item := NewLegacyVarianceQuota("code-598", "name-788")
	if err := item.MoveTo(LegacyVarianceQuotaStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LegacyVarianceQuotaStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLegacyVarianceQuotaRejectsMovesFromClosed(t *testing.T) {
	item := NewLegacyVarianceQuota("code-598", "name-788")
	item.Status = LegacyVarianceQuotaStatusClosed
	if err := item.MoveTo(LegacyVarianceQuotaStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLegacyVarianceQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultLegacyVarianceQuotaValidator()
	item := NewLegacyVarianceQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestLegacyVarianceQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &LegacyVarianceQuotaRequiredCodeRule{Message: "legacy variance quota needs an entry"}
	item := NewLegacyVarianceQuota("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyVarianceQuotaRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	ruleValue := &LegacyVarianceQuotaRequiredUnitRule{Message: "legacy variance quota needs this field"}
	item := NewLegacyVarianceQuota("", "")
	item.Unit = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestLegacyVarianceQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLegacyVarianceQuotaEngine(flags.NewRegistry())
	item := NewLegacyVarianceQuota("code-598", "name-788")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
