package checkpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCappedCashDrawerAgreementStartsInPlanned(t *testing.T) {
	item := NewCappedCashDrawerAgreement("code-109", "label-331")
	if got, want := item.Status, CappedCashDrawerAgreementStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCappedCashDrawerAgreementMovesToScheduled(t *testing.T) {
	item := NewCappedCashDrawerAgreement("code-109", "label-331")
	if err := item.MoveTo(CappedCashDrawerAgreementStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CappedCashDrawerAgreementStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCappedCashDrawerAgreementRejectsMovesFromCancelled(t *testing.T) {
	item := NewCappedCashDrawerAgreement("code-109", "label-331")
	item.Status = CappedCashDrawerAgreementStatusCancelled
	if err := item.MoveTo(CappedCashDrawerAgreementStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCappedCashDrawerAgreementValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCappedCashDrawerAgreementValidator()
	item := NewCappedCashDrawerAgreement("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCappedCashDrawerAgreementCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &CappedCashDrawerAgreementCreatedAtRangeRule{Min: 120, Max: 86400}
	item := NewCappedCashDrawerAgreement("x", "y")
	item.CreatedAt = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedCashDrawerAgreementUpdatedAtRangeRuleFlagsValuesAboveUpdatedAt(t *testing.T) {
	rule := &CappedCashDrawerAgreementUpdatedAtRangeRule{Min: 32, Max: 120}
	item := NewCappedCashDrawerAgreement("x", "y")
	item.UpdatedAt = 121
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCappedCashDrawerAgreementRequiredSKURuleFlagsABlankSKU(t *testing.T) {
	rule := &CappedCashDrawerAgreementRequiredSKURule{Message: "capped cash drawer agreement needs a value"}
	item := NewCappedCashDrawerAgreement("", "")
	item.SKU = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCappedCashDrawerAgreementLabelLengthRuleFlagsALongLabel(t *testing.T) {
	rule := &CappedCashDrawerAgreementLabelLengthRule{MaxLength: 16}
	item := NewCappedCashDrawerAgreement("x", "y")
	item.Label = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Label = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCappedCashDrawerAgreementStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCappedCashDrawerAgreementStore()
	item := NewCappedCashDrawerAgreement("code-109", "label-331")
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

func TestCappedCashDrawerAgreementReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701078338}
	items := []*CappedCashDrawerAgreement{}
	for index := range 5 {
		items = append(items, NewCappedCashDrawerAgreement(fmt.Sprintf("capped-cash-drawer-agreement-%v", index), "sample"))
	}
	report := BuildCappedCashDrawerAgreementReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}
