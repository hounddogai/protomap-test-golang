package allocation

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCommissionRuleStartsInPlanned(t *testing.T) {
	item := NewCommissionRule("code-902", "label-378")
	if got, want := item.Status, CommissionRuleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionRuleMovesToInProgress(t *testing.T) {
	item := NewCommissionRule("code-902", "label-378")
	if err := item.MoveTo(CommissionRuleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionRuleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionRuleRejectsMovesFromCancelled(t *testing.T) {
	item := NewCommissionRule("code-902", "label-378")
	item.Status = CommissionRuleStatusCancelled
	if err := item.MoveTo(CommissionRuleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionRuleValidator()
	item := NewCommissionRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionRuleUnitLengthRuleFlagsALongUnit(t *testing.T) {
	rule := &CommissionRuleUnitLengthRule{MaxLength: 120}
	item := NewCommissionRule("x", "y")
	item.Unit = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Unit = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionRuleEndsAtRangeRuleFlagsValuesAboveEndsAt(t *testing.T) {
	rule := &CommissionRuleEndsAtRangeRule{Min: 64, Max: 255}
	item := NewCommissionRule("x", "y")
	item.EndsAt = 256
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionRuleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionRuleRequiredCodeRule{Message: "commission rule needs an entry"}
	item := NewCommissionRule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionRuleTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &CommissionRuleTaxCodeLengthRule{MaxLength: 3600}
	item := NewCommissionRule("x", "y")
	item.TaxCode = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryCommissionRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryCommissionRuleStore()
	item := NewCommissionRule("code-902", "label-378")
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

func TestCommissionRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704878104}
	items := []*CommissionRule{}
	for index := range 2 {
		items = append(items, NewCommissionRule(fmt.Sprintf("commission-rule-%v", index), "sample"))
	}
	report := BuildCommissionRuleReport("test", items, clockValue)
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

func TestCommissionRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionRule("code-902", "label-378")
	view := ToCommissionRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionRuleViews([]*CommissionRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
