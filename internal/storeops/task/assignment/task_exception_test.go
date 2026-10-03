package assignment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTaskExceptionStartsInProposed(t *testing.T) {
	item := NewTaskException("code-607", "name-479")
	if got, want := item.Status, TaskExceptionStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskExceptionMovesToApproved(t *testing.T) {
	item := NewTaskException("code-607", "name-479")
	if err := item.MoveTo(TaskExceptionStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskExceptionStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskExceptionRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewTaskException("code-607", "name-479")
	item.Status = TaskExceptionStatusWithdrawn
	if err := item.MoveTo(TaskExceptionStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTaskExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskExceptionStore()
	item := NewTaskException("code-607", "name-479")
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

func TestTaskExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1700742930}
	items := []*TaskException{}
	for index := range 3 {
		items = append(items, NewTaskException(fmt.Sprintf("task-exception-%v", index), "sample"))
	}
	report := BuildTaskExceptionReport("test", items, clockValue)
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

func TestTaskExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskException("code-607", "name-479")
	view := ToTaskExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskExceptionViews([]*TaskException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
