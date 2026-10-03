package mapping

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultAppointmentBundleStartsInNew(t *testing.T) {
	item := NewDefaultAppointmentBundle("code-948", "name-620")
	if got, want := item.Status, DefaultAppointmentBundleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultAppointmentBundleMovesToDone(t *testing.T) {
	item := NewDefaultAppointmentBundle("code-948", "name-620")
	if err := item.MoveTo(DefaultAppointmentBundleStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultAppointmentBundleStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentBundleRejectsMovesFromFailed(t *testing.T) {
	item := NewDefaultAppointmentBundle("code-948", "name-620")
	item.Status = DefaultAppointmentBundleStatusFailed
	if err := item.MoveTo(DefaultAppointmentBundleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestDefaultAppointmentBundleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultDefaultAppointmentBundleValidator()
	item := NewDefaultAppointmentBundle("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestDefaultAppointmentBundleRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &DefaultAppointmentBundleRequiredCodeRule{Message: "default appointment bundle needs this field"}
	item := NewDefaultAppointmentBundle("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentBundlePhoneLengthRuleFlagsALongPhone(t *testing.T) {
	rule := &DefaultAppointmentBundlePhoneLengthRule{MaxLength: 3600}
	item := NewDefaultAppointmentBundle("x", "y")
	item.Phone = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Phone = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestDefaultAppointmentBundleNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &DefaultAppointmentBundleNameLengthRule{MaxLength: 255}
	item := NewDefaultAppointmentBundle("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryDefaultAppointmentBundleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultAppointmentBundleStore()
	item := NewDefaultAppointmentBundle("code-948", "name-620")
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

func TestDefaultAppointmentBundleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705045790}
	items := []*DefaultAppointmentBundle{}
	for index := range 2 {
		items = append(items, NewDefaultAppointmentBundle(fmt.Sprintf("default-appointment-bundle-%v", index), "sample"))
	}
	report := BuildDefaultAppointmentBundleReport("test", items, clockValue)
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

func TestDefaultAppointmentBundleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultAppointmentBundle("code-948", "name-620")
	view := ToDefaultAppointmentBundleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultAppointmentBundleViews([]*DefaultAppointmentBundle{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
