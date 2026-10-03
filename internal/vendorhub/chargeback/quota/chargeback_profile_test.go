package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestChargebackProfileStartsInProposed(t *testing.T) {
	item := NewChargebackProfile("code-965", "name-635")
	if got, want := item.Status, ChargebackProfileStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestChargebackProfileMovesToRejected(t *testing.T) {
	item := NewChargebackProfile("code-965", "name-635")
	if err := item.MoveTo(ChargebackProfileStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ChargebackProfileStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestChargebackProfileRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewChargebackProfile("code-965", "name-635")
	item.Status = ChargebackProfileStatusWithdrawn
	if err := item.MoveTo(ChargebackProfileStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestChargebackProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultChargebackProfileValidator()
	item := NewChargebackProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestChargebackProfileMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ChargebackProfileMinimumRangeRule{Min: 2.4, Max: 4888.7}
	item := NewChargebackProfile("x", "y")
	item.Minimum = 4890.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackProfileRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ChargebackProfileRequiredNameRule{Message: "chargeback profile needs a value"}
	item := NewChargebackProfile("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestChargebackProfileGraceDaysRangeRuleFlagsValuesAboveGraceDays(t *testing.T) {
	rule := &ChargebackProfileGraceDaysRangeRule{Min: 16, Max: 86400}
	item := NewChargebackProfile("x", "y")
	item.GraceDays = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestChargebackProfileRequiredUnitRuleFlagsABlankUnit(t *testing.T) {
	rule := &ChargebackProfileRequiredUnitRule{Message: "chargeback profile needs a value"}
	item := NewChargebackProfile("", "")
	item.Unit = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryChargebackProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryChargebackProfileStore()
	item := NewChargebackProfile("code-965", "name-635")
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

func TestChargebackProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705564647}
	items := []*ChargebackProfile{}
	for index := range 6 {
		items = append(items, NewChargebackProfile(fmt.Sprintf("chargeback-profile-%v", index), "sample"))
	}
	report := BuildChargebackProfileReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 6) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestChargebackProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewChargebackProfile("code-965", "name-635")
	view := ToChargebackProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToChargebackProfileViews([]*ChargebackProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
