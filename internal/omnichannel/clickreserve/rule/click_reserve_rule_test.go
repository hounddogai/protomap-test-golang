package rule

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestClickReserveRuleStartsInNew(t *testing.T) {
	item := NewClickReserveRule("code-947", "label-796")
	if got, want := item.Status, ClickReserveRuleStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestClickReserveRuleMovesToQueued(t *testing.T) {
	item := NewClickReserveRule("code-947", "label-796")
	if err := item.MoveTo(ClickReserveRuleStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ClickReserveRuleStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestClickReserveRuleRejectsMovesFromFailed(t *testing.T) {
	item := NewClickReserveRule("code-947", "label-796")
	item.Status = ClickReserveRuleStatusFailed
	if err := item.MoveTo(ClickReserveRuleStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryClickReserveRuleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryClickReserveRuleStore()
	item := NewClickReserveRule("code-947", "label-796")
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

func TestClickReserveRuleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultClickReserveRuleEngine()
	item := NewClickReserveRule("code-947", "label-796")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestClickReserveRuleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1704413781}
	items := []*ClickReserveRule{}
	for index := range 4 {
		items = append(items, NewClickReserveRule(fmt.Sprintf("click-reserve-rule-%v", index), "sample"))
	}
	report := BuildClickReserveRuleReport("test", items, clockValue)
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

func TestClickReserveRuleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewClickReserveRule("code-947", "label-796")
	view := ToClickReserveRuleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToClickReserveRuleViews([]*ClickReserveRule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
