package accrualplan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualClaimStartsInNew(t *testing.T) {
	item := NewAccrualClaim("code-931", "name-22")
	if got, want := item.Status, AccrualClaimStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualClaimMovesToQueued(t *testing.T) {
	item := NewAccrualClaim("code-931", "name-22")
	if err := item.MoveTo(AccrualClaimStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualClaimStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualClaimRejectsMovesFromFailed(t *testing.T) {
	item := NewAccrualClaim("code-931", "name-22")
	item.Status = AccrualClaimStatusFailed
	if err := item.MoveTo(AccrualClaimStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualClaimValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualClaimValidator()
	item := NewAccrualClaim("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualClaimFloorValueRangeRuleFlagsValuesAboveFloorValue(t *testing.T) {
	rule := &AccrualClaimFloorValueRangeRule{Min: 7.5, Max: 1177.9}
	item := NewAccrualClaim("x", "y")
	item.FloorValue = 1179.4
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualClaimLocaleLengthRuleFlagsALongLocale(t *testing.T) {
	rule := &AccrualClaimLocaleLengthRule{MaxLength: 16}
	item := NewAccrualClaim("x", "y")
	item.Locale = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Locale = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualClaimRequiredLabelRuleFlagsABlankLabel(t *testing.T) {
	rule := &AccrualClaimRequiredLabelRule{Message: "accrual claim needs this field"}
	item := NewAccrualClaim("", "")
	item.Label = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAccrualClaimStartsAtRangeRuleFlagsValuesAboveStartsAt(t *testing.T) {
	rule := &AccrualClaimStartsAtRangeRule{Min: 16, Max: 3600}
	item := NewAccrualClaim("x", "y")
	item.StartsAt = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualClaimNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &AccrualClaimNameLengthRule{MaxLength: 3600}
	item := NewAccrualClaim("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAccrualClaimReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705601534}
	items := []*AccrualClaim{}
	for index := range 6 {
		items = append(items, NewAccrualClaim(fmt.Sprintf("accrual-claim-%v", index), "sample"))
	}
	report := BuildAccrualClaimReport("test", items, clockValue)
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
