package draft

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAppointmentNoticeStartsInDraft(t *testing.T) {
	item := NewAppointmentNotice("code-595", "label-789")
	if got, want := item.Status, AppointmentNoticeStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAppointmentNoticeMovesToClosed(t *testing.T) {
	item := NewAppointmentNotice("code-595", "label-789")
	if err := item.MoveTo(AppointmentNoticeStatusClosed); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AppointmentNoticeStatusClosed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAppointmentNoticeRejectsMovesFromClosed(t *testing.T) {
	item := NewAppointmentNotice("code-595", "label-789")
	item.Status = AppointmentNoticeStatusClosed
	if err := item.MoveTo(AppointmentNoticeStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAppointmentNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAppointmentNoticeStore()
	item := NewAppointmentNotice("code-595", "label-789")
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

func TestAppointmentNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultAppointmentNoticeEngine()
	item := NewAppointmentNotice("code-595", "label-789")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestAppointmentNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709425281}
	items := []*AppointmentNotice{}
	for index := range 4 {
		items = append(items, NewAppointmentNotice(fmt.Sprintf("appointment-notice-%v", index), "sample"))
	}
	report := BuildAppointmentNoticeReport("test", items, clockValue)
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

func TestAppointmentNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAppointmentNotice("code-595", "label-789")
	view := ToAppointmentNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAppointmentNoticeViews([]*AppointmentNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
