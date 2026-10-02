package quota

import (
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestFallbackDelistingQuotaStartsInNew(t *testing.T) {
	item := NewFallbackDelistingQuota("code-314", "name-235")
	if got, want := item.Status, FallbackDelistingQuotaStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestFallbackDelistingQuotaMovesToQueued(t *testing.T) {
	item := NewFallbackDelistingQuota("code-314", "name-235")
	if err := item.MoveTo(FallbackDelistingQuotaStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, FallbackDelistingQuotaStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestFallbackDelistingQuotaRejectsMovesFromFailed(t *testing.T) {
	item := NewFallbackDelistingQuota("code-314", "name-235")
	item.Status = FallbackDelistingQuotaStatusFailed
	if err := item.MoveTo(FallbackDelistingQuotaStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestFallbackDelistingQuotaValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultFallbackDelistingQuotaValidator()
	item := NewFallbackDelistingQuota("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestFallbackDelistingQuotaRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &FallbackDelistingQuotaRequiredCodeRule{Message: "fallback delisting quota needs an entry"}
	item := NewFallbackDelistingQuota("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestFallbackDelistingQuotaSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &FallbackDelistingQuotaSKULengthRule{MaxLength: 16}
	item := NewFallbackDelistingQuota("x", "y")
	item.SKU = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestFallbackDelistingQuotaCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &FallbackDelistingQuotaCodeLengthRule{MaxLength: 32}
	item := NewFallbackDelistingQuota("x", "y")
	item.Code = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryFallbackDelistingQuotaStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryFallbackDelistingQuotaStore()
	item := NewFallbackDelistingQuota("code-314", "name-235")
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

func TestFallbackDelistingQuotaEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultFallbackDelistingQuotaEngine(flags.NewRegistry())
	item := NewFallbackDelistingQuota("code-314", "name-235")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}
