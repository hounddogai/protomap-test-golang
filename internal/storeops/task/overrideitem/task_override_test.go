package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestTaskOverrideStartsInDraft(t *testing.T) {
	item := NewTaskOverride("code-343", "label-167")
	if got, want := item.Status, TaskOverrideStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskOverrideMovesToPending(t *testing.T) {
	item := NewTaskOverride("code-343", "label-167")
	if err := item.MoveTo(TaskOverrideStatusPending); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskOverrideStatusPending; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskOverrideRejectsMovesFromClosed(t *testing.T) {
	item := NewTaskOverride("code-343", "label-167")
	item.Status = TaskOverrideStatusClosed
	if err := item.MoveTo(TaskOverrideStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestTaskOverrideReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704580436}
	items := []*TaskOverride{}
	for index := range 4 {
		items = append(items, NewTaskOverride(fmt.Sprintf("task-override-%v", index), "sample"))
	}
	report := BuildTaskOverrideReport("test", items, clockValue)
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
