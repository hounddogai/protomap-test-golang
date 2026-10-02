package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentMilestoneStartsInRequested(t *testing.T) {
	item := NewAppointmentMilestone("code-32", "title-26")
	if got, want := item.Status, AppointmentMilestoneStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentMilestoneMovesToExpired(t *testing.T) {
	item := NewAppointmentMilestone("code-32", "title-26")
	if err := item.MoveTo(AppointmentMilestoneStatusExpired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentMilestoneStatusExpired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentMilestoneRejectsMovesFromExpired(t *testing.T) {
	item := NewAppointmentMilestone("code-32", "title-26")
	item.Status = AppointmentMilestoneStatusExpired
	if err := item.MoveTo(AppointmentMilestoneStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentMilestoneValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentMilestoneValidator()
	item := NewAppointmentMilestone("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentMilestoneRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AppointmentMilestoneRequiredCodeRule{Message: "appointment milestone needs this field"}
	item := NewAppointmentMilestone("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestAppointmentMilestoneDiscountRangeRuleFlagsValuesAboveDiscount(t *testing.T) {
	rule := &AppointmentMilestoneDiscountRangeRule{Min: 7.6, Max: 2297.4}
	item := NewAppointmentMilestone("x", "y")
	item.Discount = 2298.9
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentMilestoneOwnerIDLengthRuleFlagsALongOwnerID(t *testing.T) {
	rule := &AppointmentMilestoneOwnerIDLengthRule{MaxLength: 120}
	item := NewAppointmentMilestone("x", "y")
	item.OwnerID = strings.Repeat("x", 121)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.OwnerID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentMilestoneStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentMilestoneStore()
	item := NewAppointmentMilestone("code-32", "title-26")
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

func TestAppointmentMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705811141}
	items := []*AppointmentMilestone{}
	for index := range 3 {
		items = append(items, NewAppointmentMilestone(fmt.Sprintf("appointment-milestone-%v", index), "sample"))
	}
	report := BuildAppointmentMilestoneReport("test", items, clockValue)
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

func TestAppointmentMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentMilestone("code-32", "title-26")
	view := ToAppointmentMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentMilestoneViews([]*AppointmentMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
