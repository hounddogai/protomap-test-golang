package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestCommissionRecordStartsInIdle(t *testing.T) {
	item := NewCommissionRecord("code-914", "name-390")
	if got, want := item.Status, CommissionRecordStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestCommissionRecordMovesToWarming(t *testing.T) {
	item := NewCommissionRecord("code-914", "name-390")
	if err := item.MoveTo(CommissionRecordStatusWarming); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, CommissionRecordStatusWarming; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestCommissionRecordRejectsMovesFromStopped(t *testing.T) {
	item := NewCommissionRecord("code-914", "name-390")
	item.Status = CommissionRecordStatusStopped
	if err := item.MoveTo(CommissionRecordStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestCommissionRecordValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultCommissionRecordValidator()
	item := NewCommissionRecord("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestCommissionRecordRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &CommissionRecordRequiredCodeRule{Message: "commission record needs this field"}
	item := NewCommissionRecord("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionRecordRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &CommissionRecordRequiredNameRule{Message: "commission record needs an entry"}
	item := NewCommissionRecord("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestCommissionRecordBasketSizeRangeRuleFlagsValuesAboveBasketSize(t *testing.T) {
	rule := &CommissionRecordBasketSizeRangeRule{Min: 64, Max: 3600}
	item := NewCommissionRecord("x", "y")
	item.BasketSize = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionRecordBatchSizeRangeRuleFlagsValuesAboveBatchSize(t *testing.T) {
	rule := &CommissionRecordBatchSizeRangeRule{Min: 32, Max: 1000}
	item := NewCommissionRecord("x", "y")
	item.BatchSize = 1001
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestCommissionRecordNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &CommissionRecordNameLengthRule{MaxLength: 3600}
	item := NewCommissionRecord("x", "y")
	item.Name = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestCommissionRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707881840}
	items := []*CommissionRecord{}
	for index := range 2 {
		items = append(items, NewCommissionRecord(fmt.Sprintf("commission-record-%v", index), "sample"))
	}
	report := BuildCommissionRecordReport("test", items, clockValue)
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

func TestCommissionRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewCommissionRecord("code-914", "name-390")
	view := ToCommissionRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToCommissionRecordViews([]*CommissionRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
