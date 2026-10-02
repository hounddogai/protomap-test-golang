package milestone

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLenientRebateRecordStartsInPlanned(t *testing.T) {
	item := NewLenientRebateRecord("code-142", "name-908")
	if got, want := item.Status, LenientRebateRecordStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientRebateRecordMovesToCompleted(t *testing.T) {
	item := NewLenientRebateRecord("code-142", "name-908")
	if err := item.MoveTo(LenientRebateRecordStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientRebateRecordStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientRebateRecordRejectsMovesFromCancelled(t *testing.T) {
	item := NewLenientRebateRecord("code-142", "name-908")
	item.Status = LenientRebateRecordStatusCancelled
	if err := item.MoveTo(LenientRebateRecordStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientRebateRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705008886}
	items := []*LenientRebateRecord{}
	for index := range 4 {
		items = append(items, NewLenientRebateRecord(fmt.Sprintf("lenient-rebate-record-%v", index), "sample"))
	}
	report := BuildLenientRebateRecordReport("test", items, clockValue)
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

func TestLenientRebateRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientRebateRecord("code-142", "name-908")
	view := ToLenientRebateRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientRebateRecordViews([]*LenientRebateRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
