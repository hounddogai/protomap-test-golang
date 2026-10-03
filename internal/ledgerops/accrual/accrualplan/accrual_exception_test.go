package accrualplan

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAccrualExceptionStartsInNew(t *testing.T) {
	item := NewAccrualException("code-80", "label-312")
	if got, want := item.Status, AccrualExceptionStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAccrualExceptionMovesToRunning(t *testing.T) {
	item := NewAccrualException("code-80", "label-312")
	if err := item.MoveTo(AccrualExceptionStatusRunning); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AccrualExceptionStatusRunning; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAccrualExceptionRejectsMovesFromFailed(t *testing.T) {
	item := NewAccrualException("code-80", "label-312")
	item.Status = AccrualExceptionStatusFailed
	if err := item.MoveTo(AccrualExceptionStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAccrualExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAccrualExceptionStore()
	item := NewAccrualException("code-80", "label-312")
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

func TestAccrualExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700312083}
	items := []*AccrualException{}
	for index := range 2 {
		items = append(items, NewAccrualException(fmt.Sprintf("accrual-exception-%v", index), "sample"))
	}
	report := BuildAccrualExceptionReport("test", items, clockValue)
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

func TestAccrualExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAccrualException("code-80", "label-312")
	view := ToAccrualExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAccrualExceptionViews([]*AccrualException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
