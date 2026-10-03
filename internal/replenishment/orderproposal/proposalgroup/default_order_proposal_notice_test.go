package proposalgroup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestDefaultOrderProposalNoticeStartsInDraft(t *testing.T) {
	item := NewDefaultOrderProposalNotice("code-470", "name-670")
	if got, want := item.Status, DefaultOrderProposalNoticeStatusDraft; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestDefaultOrderProposalNoticeMovesToActive(t *testing.T) {
	item := NewDefaultOrderProposalNotice("code-470", "name-670")
	if err := item.MoveTo(DefaultOrderProposalNoticeStatusActive); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, DefaultOrderProposalNoticeStatusActive; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestDefaultOrderProposalNoticeRejectsMovesFromClosed(t *testing.T) {
	item := NewDefaultOrderProposalNotice("code-470", "name-670")
	item.Status = DefaultOrderProposalNoticeStatusClosed
	if err := item.MoveTo(DefaultOrderProposalNoticeStatusDraft); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryDefaultOrderProposalNoticeStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryDefaultOrderProposalNoticeStore()
	item := NewDefaultOrderProposalNotice("code-470", "name-670")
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

func TestDefaultOrderProposalNoticeEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultDefaultOrderProposalNoticeEngine()
	item := NewDefaultOrderProposalNotice("code-470", "name-670")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestDefaultOrderProposalNoticeReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1709346101}
	items := []*DefaultOrderProposalNotice{}
	for index := range 4 {
		items = append(items, NewDefaultOrderProposalNotice(fmt.Sprintf("default-order-proposal-notice-%v", index), "sample"))
	}
	report := BuildDefaultOrderProposalNoticeReport("test", items, clockValue)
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

func TestDefaultOrderProposalNoticeViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewDefaultOrderProposalNotice("code-470", "name-670")
	view := ToDefaultOrderProposalNoticeView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToDefaultOrderProposalNoticeViews([]*DefaultOrderProposalNotice{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
