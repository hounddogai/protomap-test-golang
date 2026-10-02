package remittanceadjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestGlobalRemittanceExceptionStartsInOpen(t *testing.T) {
	item := NewGlobalRemittanceException("code-196", "label-121")
	if got, want := item.Status, GlobalRemittanceExceptionStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestGlobalRemittanceExceptionMovesToReopened(t *testing.T) {
	item := NewGlobalRemittanceException("code-196", "label-121")
	if err := item.MoveTo(GlobalRemittanceExceptionStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, GlobalRemittanceExceptionStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestGlobalRemittanceExceptionRejectsMovesFromArchived(t *testing.T) {
	item := NewGlobalRemittanceException("code-196", "label-121")
	item.Status = GlobalRemittanceExceptionStatusArchived
	if err := item.MoveTo(GlobalRemittanceExceptionStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryGlobalRemittanceExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryGlobalRemittanceExceptionStore()
	item := NewGlobalRemittanceException("code-196", "label-121")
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

func TestGlobalRemittanceExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707584469}
	items := []*GlobalRemittanceException{}
	for index := range 2 {
		items = append(items, NewGlobalRemittanceException(fmt.Sprintf("global-remittance-exception-%v", index), "sample"))
	}
	report := BuildGlobalRemittanceExceptionReport("test", items, clockValue)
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

func TestGlobalRemittanceExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewGlobalRemittanceException("code-196", "label-121")
	view := ToGlobalRemittanceExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToGlobalRemittanceExceptionViews([]*GlobalRemittanceException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
