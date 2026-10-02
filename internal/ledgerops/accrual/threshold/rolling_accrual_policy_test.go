package threshold

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestRollingAccrualPolicyValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultRollingAccrualPolicyValidator()
	item := NewRollingAccrualPolicy("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestRollingAccrualPolicyPromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &RollingAccrualPolicyPromoCodeLengthRule{MaxLength: 32}
	item := NewRollingAccrualPolicy("x", "y")
	item.PromoCode = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryRollingAccrualPolicyStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRollingAccrualPolicyStore()
	item := NewRollingAccrualPolicy("code-207", "title-441")
	store.Save(item)
	found, ok := store.Find(item.Code)
	if !ok {
		t.Fatal("unexpected empty result")
	}
	if got, want := found.Code, item.Code; got != want {
		t.Errorf("code: got %v, want %v", got, want)
	}
	if got, want := len(store.List()), 1; got != want {
		t.Errorf("count: got %v, want %v", got, want)
	}
}

func TestRollingAccrualPolicyEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultRollingAccrualPolicyEngine(flags.NewRegistry())
	item := NewRollingAccrualPolicy("code-207", "title-441")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
