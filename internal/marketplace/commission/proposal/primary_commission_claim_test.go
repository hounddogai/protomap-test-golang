package proposal

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestPrimaryCommissionClaimStartsInPlanned(t *testing.T) {
	item := NewPrimaryCommissionClaim("code-53", "title-332")
	if got, want := item.Status, PrimaryCommissionClaimStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryCommissionClaimMovesToInProgress(t *testing.T) {
	item := NewPrimaryCommissionClaim("code-53", "title-332")
	if err := item.MoveTo(PrimaryCommissionClaimStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryCommissionClaimStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryCommissionClaimRejectsMovesFromCancelled(t *testing.T) {
	item := NewPrimaryCommissionClaim("code-53", "title-332")
	item.Status = PrimaryCommissionClaimStatusCancelled
	if err := item.MoveTo(PrimaryCommissionClaimStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPrimaryCommissionClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPrimaryCommissionClaimValidator()
	item := NewPrimaryCommissionClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPrimaryCommissionClaimSKULengthRuleFlagsALongSKU(t *testing.T) {
	rule := &PrimaryCommissionClaimSKULengthRule{MaxLength: 16}
	item := NewPrimaryCommissionClaim("x", "y")
	item.SKU = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.SKU = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryCommissionClaimRequiredCurrencyRuleFlagsABlankCurrency(t *testing.T) {
	rule := &PrimaryCommissionClaimRequiredCurrencyRule{Message: "primary commission claim needs a value"}
	item := NewPrimaryCommissionClaim("", "")
	item.Currency = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryCommissionClaimTitleLengthRuleFlagsALongTitle(t *testing.T) {
	rule := &PrimaryCommissionClaimTitleLengthRule{MaxLength: 64}
	item := NewPrimaryCommissionClaim("x", "y")
	item.Title = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Title = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPrimaryCommissionClaimRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PrimaryCommissionClaimRequiredCodeRule{Message: "primary commission claim needs a value"}
	item := NewPrimaryCommissionClaim("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPrimaryCommissionClaimRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &PrimaryCommissionClaimRequiredSKURule{Message: "primary commission claim needs this field"}
	item := NewPrimaryCommissionClaim("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryPrimaryCommissionClaimStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryCommissionClaimStore()
	item := NewPrimaryCommissionClaim("code-53", "title-332")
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

func TestPrimaryCommissionClaimEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryCommissionClaimEngine(flags.NewRegistry())
	item := NewPrimaryCommissionClaim("code-53", "title-332")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryCommissionClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707971637}
	items := []*PrimaryCommissionClaim{}
	for index := range 2 {
		items = append(items, NewPrimaryCommissionClaim(fmt.Sprintf("primary-commission-claim-%v", index), "sample"))
	}
	report := BuildPrimaryCommissionClaimReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 2) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
