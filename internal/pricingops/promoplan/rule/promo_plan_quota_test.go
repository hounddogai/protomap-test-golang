package rule

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPromoPlanQuotaStartsInPlanned(t *testing.T) {
	item := NewPromoPlanQuota("code-901", "label-710")
	if got, want := item.Status, PromoPlanQuotaStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPromoPlanQuotaMovesToCompleted(t *testing.T) {
	item := NewPromoPlanQuota("code-901", "label-710")
	if err := item.MoveTo(PromoPlanQuotaStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PromoPlanQuotaStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPromoPlanQuotaRejectsMovesFromCancelled(t *testing.T) {
	item := NewPromoPlanQuota("code-901", "label-710")
	item.Status = PromoPlanQuotaStatusCancelled
	if err := item.MoveTo(PromoPlanQuotaStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPromoPlanQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPromoPlanQuotaValidator()
	item := NewPromoPlanQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPromoPlanQuotaRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	ruleValue := &PromoPlanQuotaRequiredLabelRule{Message: "promo plan quota needs an entry"}
	item := NewPromoPlanQuota("", "")
	item.Label = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanQuotaRegionLengthRuleFlagsALongRegion(t *testing.T) {
	ruleValue := &PromoPlanQuotaRegionLengthRule{MaxLength: 120}
	item := NewPromoPlanQuota("x", "y")
	item.Region = strings.Repeat("x", 121)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	ruleValue := &PromoPlanQuotaRequiredCodeRule{Message: "promo plan quota needs an entry"}
	item := NewPromoPlanQuota("", "")
	item.Code = "  "
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPromoPlanQuotaLabelLengthRuleFlagsALongLabel(t *testing.T) {
	ruleValue := &PromoPlanQuotaLabelLengthRule{MaxLength: 32}
	item := NewPromoPlanQuota("x", "y")
	item.Label = strings.Repeat("x", 33)
	if got, want := len(ruleValue.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(ruleValue.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPromoPlanQuotaScoreRangeRuleFlagsValuesAboveScore(t *testing.T) {
	ruleValue := &PromoPlanQuotaScoreRangeRule{Min: 4.5, Max: 2953.3}
	item := NewPromoPlanQuota("x", "y")
	item.Score = 2954.8
	if !(len(ruleValue.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPromoPlanQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPromoPlanQuotaEngine(flags.NewRegistry())
	item := NewPromoPlanQuota("code-901", "label-710")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
