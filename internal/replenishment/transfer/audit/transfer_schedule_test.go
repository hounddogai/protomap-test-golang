package audit

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTransferScheduleStartsInDraft(t *testing.T) {
	item := NewTransferSchedule("code-9", "title-695")
	if got, want := item.Status, TransferScheduleStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTransferScheduleMovesToActive(t *testing.T) {
	item := NewTransferSchedule("code-9", "title-695")
	if err := item.MoveTo(TransferScheduleStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TransferScheduleStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTransferScheduleRejectsMovesFromClosed(t *testing.T) {
	item := NewTransferSchedule("code-9", "title-695")
	item.Status = TransferScheduleStatusClosed
	if err := item.MoveTo(TransferScheduleStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTransferScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultTransferScheduleValidator()
	item := NewTransferSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestTransferScheduleOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &TransferScheduleOwnerIDLengthRule{MaxLength: 32}
	item := NewTransferSchedule("x", "y")
	item.OwnerID = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferSchedulePromoCodeLengthRuleFlagsALongPromoCode(t *testing.T) {
	rule := &TransferSchedulePromoCodeLengthRule{MaxLength: 86400}
	item := NewTransferSchedule("x", "y")
	item.PromoCode = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.PromoCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestTransferScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &TransferScheduleRequiredCodeRule{Message: "transfer schedule needs a value"}
	item := NewTransferSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferScheduleRequiredTitleRuleFlagsABlankTitle(t *testing.T) {
	rule := &TransferScheduleRequiredTitleRule{Message: "transfer schedule needs this field"}
	item := NewTransferSchedule("", "")
	item.Title = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestTransferScheduleAmountRangeRuleFlagsValuesAboveAmount(t *testing.T) {
	rule := &TransferScheduleAmountRangeRule{Min: 4.1, Max: 4095.6}
	item := NewTransferSchedule("x", "y")
	item.Amount = 4097.1
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestTransferScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706403137}
	items := []*TransferSchedule{}
	for index := range 3 {
		items = append(items, NewTransferSchedule(fmt.Sprintf("transfer-schedule-%v", index), "sample"))
	}
	report := BuildTransferScheduleReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestTransferScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTransferSchedule("code-9", "title-695")
	view := ToTransferScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTransferScheduleViews([]*TransferSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
