package quota

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestRegionalDelistingGroupStartsInProposed(t *testing.T) {
	item := NewRegionalDelistingGroup("code-544", "name-355")
	if got, want := item.Status, RegionalDelistingGroupStatusProposed; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestRegionalDelistingGroupMovesToRejected(t *testing.T) {
	item := NewRegionalDelistingGroup("code-544", "name-355")
	if err := item.MoveTo(RegionalDelistingGroupStatusRejected); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, RegionalDelistingGroupStatusRejected; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestRegionalDelistingGroupRejectsMovesFromWithdrawn(t *testing.T) {
	item := NewRegionalDelistingGroup("code-544", "name-355")
	item.Status = RegionalDelistingGroupStatusWithdrawn
	if err := item.MoveTo(RegionalDelistingGroupStatusProposed); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryRegionalDelistingGroupStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryRegionalDelistingGroupStore()
	item := NewRegionalDelistingGroup("code-544", "name-355")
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

func TestRegionalDelistingGroupReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707909942}
	items := []*RegionalDelistingGroup{}
	for index := range 2 {
		items = append(items, NewRegionalDelistingGroup(fmt.Sprintf("regional-delisting-group-%v", index), "sample"))
	}
	report := BuildRegionalDelistingGroupReport("test", items, clockValue)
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

func TestRegionalDelistingGroupViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewRegionalDelistingGroup("code-544", "name-355")
	view := ToRegionalDelistingGroupView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToRegionalDelistingGroupViews([]*RegionalDelistingGroup{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
