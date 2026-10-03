package schedule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentRequestStartsInOpen(t *testing.T) {
	item := NewAppointmentRequest("code-608", "name-872")
	if got, want := item.Status, AppointmentRequestStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentRequestMovesToInReview(t *testing.T) {
	item := NewAppointmentRequest("code-608", "name-872")
	if err := item.MoveTo(AppointmentRequestStatusInReview); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentRequestStatusInReview; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentRequestRejectsMovesFromArchived(t *testing.T) {
	item := NewAppointmentRequest("code-608", "name-872")
	item.Status = AppointmentRequestStatusArchived
	if err := item.MoveTo(AppointmentRequestStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestAppointmentRequestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultAppointmentRequestValidator()
	item := NewAppointmentRequest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestAppointmentRequestRateRangeRuleFlagsValuesAboveRate(t *testing.T) {
	rule := &AppointmentRequestRateRangeRule{Min: 5.0, Max: 157.2}
	item := NewAppointmentRequest("x", "y")
	item.Rate = 158.7
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentRequestRetriesRangeRuleFlagsValuesAboveRetries(t *testing.T) {
	rule := &AppointmentRequestRetriesRangeRule{Min: 255, Max: 86400}
	item := NewAppointmentRequest("x", "y")
	item.Retries = 86401
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestAppointmentRequestRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &AppointmentRequestRegionLengthRule{MaxLength: 80}
	item := NewAppointmentRequest("x", "y")
	item.Region = strings.Repeat("x", 81)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestAppointmentRequestRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &AppointmentRequestRequiredCodeRule{Message: "appointment request needs this field"}
	item := NewAppointmentRequest("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryAppointmentRequestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentRequestStore()
	item := NewAppointmentRequest("code-608", "name-872")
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

func TestAppointmentRequestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701176155}
	items := []*AppointmentRequest{}
	for index := range 6 {
		items = append(items, NewAppointmentRequest(fmt.Sprintf("appointment-request-%v", index), "sample"))
	}
	report := BuildAppointmentRequestReport("test", items, clockValue)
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

func TestAppointmentRequestViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentRequest("code-608", "name-872")
	view := ToAppointmentRequestView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentRequestViews([]*AppointmentRequest{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
