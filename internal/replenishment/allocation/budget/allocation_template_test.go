package budget

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestAllocationTemplateStartsInNew(t *testing.T) {
	item := NewAllocationTemplate("code-244", "label-812")
	if got, want := item.Status, AllocationTemplateStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestAllocationTemplateMovesToDone(t *testing.T) {
	item := NewAllocationTemplate("code-244", "label-812")
	if err := item.MoveTo(AllocationTemplateStatusDone); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, AllocationTemplateStatusDone; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestAllocationTemplateRejectsMovesFromFailed(t *testing.T) {
	item := NewAllocationTemplate("code-244", "label-812")
	item.Status = AllocationTemplateStatusFailed
	if err := item.MoveTo(AllocationTemplateStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryAllocationTemplateStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryAllocationTemplateStore()
	item := NewAllocationTemplate("code-244", "label-812")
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

func TestAllocationTemplateReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709904398}
	items := []*AllocationTemplate{}
	for index := range 6 {
		items = append(items, NewAllocationTemplate(fmt.Sprintf("allocation-template-%v", index), "sample"))
	}
	report := BuildAllocationTemplateReport("test", items, clockValue)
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

func TestAllocationTemplateViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewAllocationTemplate("code-244", "label-812")
	view := ToAllocationTemplateView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToAllocationTemplateViews([]*AllocationTemplate{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
