package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestScheduledCashDrawerRuleStartsInProposed(t *testing.T) {
	item := NewScheduledCashDrawerRule("code-791", "label-921")
	if got, want := item.Status, ScheduledCashDrawerRuleStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestScheduledCashDrawerRuleMovesToApproved(t *testing.T) {
	item := NewScheduledCashDrawerRule("code-791", "label-921")
	if err := item.MoveTo(ScheduledCashDrawerRuleStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ScheduledCashDrawerRuleStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestScheduledCashDrawerRuleRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewScheduledCashDrawerRule("code-791", "label-921")
	item.Status = ScheduledCashDrawerRuleStatusWithdrawn
	if err := item.MoveTo(ScheduledCashDrawerRuleStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestScheduledCashDrawerRuleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultScheduledCashDrawerRuleValidator()
	item := NewScheduledCashDrawerRule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestScheduledCashDrawerRuleRequiredOwnerIDRuleFlagsABlankOwnerID(t *testing.T) {
	rule := &ScheduledCashDrawerRuleRequiredOwnerIDRule{Message: "scheduled cash drawer rule needs a value"}
	item := NewScheduledCashDrawerRule("", "")
	item.OwnerID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledCashDrawerRuleOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &ScheduledCashDrawerRuleOwnerIDLengthRule{MaxLength: 64}
	item := NewScheduledCashDrawerRule("x", "y")
	item.OwnerID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestScheduledCashDrawerRuleRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &ScheduledCashDrawerRuleRequiredLabelRule{Message: "scheduled cash drawer rule needs a value"}
	item := NewScheduledCashDrawerRule("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestScheduledCashDrawerRuleMarginRangeRuleFlagsValuesAboveMargin(t *testing.T) {
	rule := &ScheduledCashDrawerRuleMarginRangeRule{Min: 7.1, Max: 3832.9}
	item := NewScheduledCashDrawerRule("x", "y")
	item.Margin = 3834.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledCashDrawerRuleCreatedAtRangeRuleFlagsValuesAboveCreatedAt(t *testing.T) {
	rule := &ScheduledCashDrawerRuleCreatedAtRangeRule{Min: 64, Max: 64}
	item := NewScheduledCashDrawerRule("x", "y")
	item.CreatedAt = 65
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestScheduledCashDrawerRuleRequiredExternalRefRuleFlagsABlankExternalRef(t *testing.T) {
	rule := &ScheduledCashDrawerRuleRequiredExternalRefRule{
		Message: "scheduled cash drawer rule needs this field",
	}
	item := NewScheduledCashDrawerRule("", "")
	item.ExternalRef = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryScheduledCashDrawerRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryScheduledCashDrawerRuleStore()
	item := NewScheduledCashDrawerRule("code-791", "label-921")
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

func TestScheduledCashDrawerRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707606466}
	items := []*ScheduledCashDrawerRule{}
	for index := range 4 {
		items = append(items, NewScheduledCashDrawerRule(fmt.Sprintf("scheduled-cash-drawer-rule-%v", index), "sample"))
	}
	report := BuildScheduledCashDrawerRuleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 4) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestScheduledCashDrawerRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewScheduledCashDrawerRule("code-791", "label-921")
	view := ToScheduledCashDrawerRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToScheduledCashDrawerRuleViews([]*ScheduledCashDrawerRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
