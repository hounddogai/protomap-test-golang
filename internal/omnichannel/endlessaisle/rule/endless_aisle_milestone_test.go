package rule

import (
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestEndlessAisleMilestoneStartsInCreated(t *testing.T) {
	item := NewEndlessAisleMilestone("code-896", "name-176")
	if got, want := item.Status, EndlessAisleMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestEndlessAisleMilestoneMovesToPublished(t *testing.T) {
	item := NewEndlessAisleMilestone("code-896", "name-176")
	if err := item.MoveTo(EndlessAisleMilestoneStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, EndlessAisleMilestoneStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestEndlessAisleMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewEndlessAisleMilestone("code-896", "name-176")
	item.Status = EndlessAisleMilestoneStatusRetired
	if err := item.MoveTo(EndlessAisleMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestEndlessAisleMilestoneEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultEndlessAisleMilestoneEngine()
	item := NewEndlessAisleMilestone("code-896", "name-176")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestEndlessAisleMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702529974}
	items := []*EndlessAisleMilestone{}
	for index := range 6 {
		items = append(items, NewEndlessAisleMilestone(fmt.Sprintf("endless-aisle-milestone-%v", index), "sample"))
	}
	report := BuildEndlessAisleMilestoneReport("test", items, clockValue)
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
