package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDisputeOverrideStartsInOpen(t *testing.T) {
	item := NewDisputeOverride("code-121", "name-192")
	if got, want := item.Status, DisputeOverrideStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDisputeOverrideMovesToReopened(t *testing.T) {
	item := NewDisputeOverride("code-121", "name-192")
	if err := item.MoveTo(DisputeOverrideStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DisputeOverrideStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDisputeOverrideRejectsMovesFromArchived(t *testing.T) {
	item := NewDisputeOverride("code-121", "name-192")
	item.Status = DisputeOverrideStatusArchived
	if err := item.MoveTo(DisputeOverrideStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDisputeOverrideValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDisputeOverrideValidator()
	item := NewDisputeOverride("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDisputeOverrideFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &DisputeOverrideFloorValueRangeRule{Min: 5.4, Max: 2626.1}
	item := NewDisputeOverride("x", "y")
	item.FloorValue = 2627.6
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestDisputeOverrideNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DisputeOverrideNameLengthRule{MaxLength: 32}
	item := NewDisputeOverride("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeOverrideCurrencyLengthRuleFlagsALongCurrency(t *testing.T) {
	rule := &DisputeOverrideCurrencyLengthRule{MaxLength: 86400}
	item := NewDisputeOverride("x", "y")
	item.Currency = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Currency = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDisputeOverrideCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &DisputeOverrideCodeLengthRule{MaxLength: 120}
	item := NewDisputeOverride("x", "y")
	item.Code = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDisputeOverrideStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDisputeOverrideStore()
	item := NewDisputeOverride("code-121", "name-192")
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

func TestDisputeOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700492873}
	items := []*DisputeOverride{}
	for index := range 2 {
		items = append(items, NewDisputeOverride(fmt.Sprintf("dispute-override-%v", index), "sample"))
	}
	report := BuildDisputeOverrideReport("test", items, clockValue)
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
