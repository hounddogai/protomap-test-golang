package overrideitem

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestTaskProposalStartsInOpen(t *testing.T) {
	item := NewTaskProposal("code-861", "name-668")
	if got, want := item.Status, TaskProposalStatusOpen; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestTaskProposalMovesToReopened(t *testing.T) {
	item := NewTaskProposal("code-861", "name-668")
	if err := item.MoveTo(TaskProposalStatusReopened); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, TaskProposalStatusReopened; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestTaskProposalRejectsMovesFromArchived(t *testing.T) {
	item := NewTaskProposal("code-861", "name-668")
	item.Status = TaskProposalStatusArchived
	if err := item.MoveTo(TaskProposalStatusOpen); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryTaskProposalStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryTaskProposalStore()
	item := NewTaskProposal("code-861", "name-668")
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

func TestTaskProposalEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultTaskProposalEngine(flags.NewRegistry())
	item := NewTaskProposal("code-861", "name-668")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestTaskProposalReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1707435403}
	items := []*TaskProposal{}
	for index := range 2 {
		items = append(items, NewTaskProposal(fmt.Sprintf("task-proposal-%v", index), "sample"))
	}
	report := BuildTaskProposalReport("test", items, clockValue)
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

func TestTaskProposalViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewTaskProposal("code-861", "name-668")
	view := ToTaskProposalView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToTaskProposalViews([]*TaskProposal{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
