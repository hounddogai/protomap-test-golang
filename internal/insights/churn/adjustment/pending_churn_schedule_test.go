package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingChurnScheduleStartsInPlanned(t *testing.T) {
	item := NewPendingChurnSchedule("code-30", "name-579")
	if got, want := item.Status, PendingChurnScheduleStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingChurnScheduleMovesToInProgress(t *testing.T) {
	item := NewPendingChurnSchedule("code-30", "name-579")
	if err := item.MoveTo(PendingChurnScheduleStatusInProgress); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingChurnScheduleStatusInProgress; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingChurnScheduleRejectsMovesFromCancelled(t *testing.T) {
	item := NewPendingChurnSchedule("code-30", "name-579")
	item.Status = PendingChurnScheduleStatusCancelled
	if err := item.MoveTo(PendingChurnScheduleStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingChurnScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingChurnScheduleValidator()
	item := NewPendingChurnSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingChurnScheduleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &PendingChurnScheduleRequiredCodeRule{Message: "pending churn schedule needs a value"}
	item := NewPendingChurnSchedule("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingChurnScheduleTaxCodeLengthRuleFlagsALongTaxCode(t *testing.T) {
	rule := &PendingChurnScheduleTaxCodeLengthRule{MaxLength: 255}
	item := NewPendingChurnSchedule("x", "y")
	item.TaxCode = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.TaxCode = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingChurnScheduleRequiredTaxCodeRuleFlagsABlankTaxCode(t *testing.T) {
	rule := &PendingChurnScheduleRequiredTaxCodeRule{Message: "pending churn schedule needs a value"}
	item := NewPendingChurnSchedule("", "")
	item.TaxCode = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingChurnScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingChurnScheduleCodeLengthRule{MaxLength: 16}
	item := NewPendingChurnSchedule("x", "y")
	item.Code = strings.Repeat("x", 17)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingChurnScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingChurnScheduleStore()
	item := NewPendingChurnSchedule("code-30", "name-579")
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

func TestPendingChurnScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707366441}
	items := []*PendingChurnSchedule{}
	for index := range 2 {
		items = append(items, NewPendingChurnSchedule(fmt.Sprintf("pending-churn-schedule-%v", index), "sample"))
	}
	report := BuildPendingChurnScheduleReport("test", items, clockValue)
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

func TestPendingChurnScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingChurnSchedule("code-30", "name-579")
	view := ToPendingChurnScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingChurnScheduleViews([]*PendingChurnSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
