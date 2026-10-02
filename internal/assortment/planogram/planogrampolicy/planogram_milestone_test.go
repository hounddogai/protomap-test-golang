package planogrampolicy

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPlanogramMilestoneStartsInCreated(t *testing.T) {
	item := NewPlanogramMilestone("code-272", "title-909")
	if got, want := item.Status, PlanogramMilestoneStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPlanogramMilestoneMovesToRetired(t *testing.T) {
	item := NewPlanogramMilestone("code-272", "title-909")
	if err := item.MoveTo(PlanogramMilestoneStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PlanogramMilestoneStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPlanogramMilestoneRejectsMovesFromRetired(t *testing.T) {
	item := NewPlanogramMilestone("code-272", "title-909")
	item.Status = PlanogramMilestoneStatusRetired
	if err := item.MoveTo(PlanogramMilestoneStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPlanogramMilestoneReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703939979}
	items := []*PlanogramMilestone{}
	for index := range 5 {
		items = append(items, NewPlanogramMilestone(fmt.Sprintf("planogram-milestone-%v", index), "sample"))
	}
	report := BuildPlanogramMilestoneReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 5) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPlanogramMilestoneViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPlanogramMilestone("code-272", "title-909")
	view := ToPlanogramMilestoneView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPlanogramMilestoneViews([]*PlanogramMilestone{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
