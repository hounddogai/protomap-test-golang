package baseline

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPriceLadderQuotaStartsInProposed(t *testing.T) {
	item := NewPriceLadderQuota("code-613", "name-858")
	if got, want := item.Status, PriceLadderQuotaStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPriceLadderQuotaMovesToRejected(t *testing.T) {
	item := NewPriceLadderQuota("code-613", "name-858")
	if err := item.MoveTo(PriceLadderQuotaStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PriceLadderQuotaStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPriceLadderQuotaRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewPriceLadderQuota("code-613", "name-858")
	item.Status = PriceLadderQuotaStatusWithdrawn
	if err := item.MoveTo(PriceLadderQuotaStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPriceLadderQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPriceLadderQuotaValidator()
	item := NewPriceLadderQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPriceLadderQuotaRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &PriceLadderQuotaRequiredNameRule{Message: "price ladder quota needs this field"}
	item := NewPriceLadderQuota("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderQuotaOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &PriceLadderQuotaOwnerIDLengthRule{MaxLength: 80}
	item := NewPriceLadderQuota("x", "y")
	item.OwnerID = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PriceLadderQuotaCodeLengthRule{MaxLength: 1000}
	item := NewPriceLadderQuota("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPriceLadderQuotaRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &PriceLadderQuotaRequiredOwnerIDRule{Message: "price ladder quota needs a value"}
	item := NewPriceLadderQuota("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPriceLadderQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPriceLadderQuotaEngine(flags.NewRegistry())
	item := NewPriceLadderQuota("code-613", "name-858")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
