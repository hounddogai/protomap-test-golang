package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestVarianceTargetStartsInProposed(t *testing.T) {
	item := NewVarianceTarget("code-405", "label-80")
	if got, want := item.Status, VarianceTargetStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestVarianceTargetMovesToApproved(t *testing.T) {
	item := NewVarianceTarget("code-405", "label-80")
	if err := item.MoveTo(VarianceTargetStatusApproved); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, VarianceTargetStatusApproved; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestVarianceTargetRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewVarianceTarget("code-405", "label-80")
	item.Status = VarianceTargetStatusWithdrawn
	if err := item.MoveTo(VarianceTargetStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestVarianceTargetReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706801157}
	items := []*VarianceTarget{}
	for index := range 5 {
		items = append(items, NewVarianceTarget(fmt.Sprintf("variance-target-%v", index), "sample"))
	}
	report := BuildVarianceTargetReport("test", items, clockValue)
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

func TestVarianceTargetViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewVarianceTarget("code-405", "label-80")
	view := ToVarianceTargetView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToVarianceTargetViews([]*VarianceTarget{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
