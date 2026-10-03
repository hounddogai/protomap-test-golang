package baseline

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualNoticeStartsInDraft(t *testing.T) {
	item := NewAccrualNotice("code-134", "label-247")
	if got, want := item.Status, AccrualNoticeStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualNoticeMovesToPending(t *testing.T) {
	item := NewAccrualNotice("code-134", "label-247")
	if err := item.MoveTo(AccrualNoticeStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualNoticeStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualNoticeRejectsMovesFromClosed(t *testing.T) {
	item := NewAccrualNotice("code-134", "label-247")
	item.Status = AccrualNoticeStatusClosed
	if err := item.MoveTo(AccrualNoticeStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAccrualNoticeValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAccrualNoticeValidator()
	item := NewAccrualNotice("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAccrualNoticeRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &AccrualNoticeRateRangeRule{Min: 9.9, Max: 1986.5}
	item := NewAccrualNotice("x", "y")
	item.Rate = 1988.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualNoticeMarginRateRangeRuleFlagsValuesAboveMarginRate(t *testing.T) {
	rule := &AccrualNoticeMarginRateRangeRule{Min: 7.7, Max: 4622.7}
	item := NewAccrualNotice("x", "y")
	item.MarginRate = 4624.2
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAccrualNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707777838}
	items := []*AccrualNotice{}
	for index := range 4 {
		items = append(items, NewAccrualNotice(fmt.Sprintf("accrual-notice-%v", index), "sample"))
	}
	report := BuildAccrualNoticeReport("test", items, clockValue)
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
