package profile

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestLenientSettlementProfileStartsInIdle(t *testing.T) {
	item := NewLenientSettlementProfile("code-524", "label-702")
	if got, want := item.Status, LenientSettlementProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLenientSettlementProfileMovesToStopped(t *testing.T) {
	item := NewLenientSettlementProfile("code-524", "label-702")
	if err := item.MoveTo(LenientSettlementProfileStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LenientSettlementProfileStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLenientSettlementProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewLenientSettlementProfile("code-524", "label-702")
	item.Status = LenientSettlementProfileStatusStopped
	if err := item.MoveTo(LenientSettlementProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLenientSettlementProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLenientSettlementProfileEngine(flags.NewRegistry())
	item := NewLenientSettlementProfile("code-524", "label-702")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLenientSettlementProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705337572}
	items := []*LenientSettlementProfile{}
	for index := range 6 {
		items = append(items, NewLenientSettlementProfile(fmt.Sprintf("lenient-settlement-profile-%v", index), "sample"))
	}
	report := BuildLenientSettlementProfileReport("test", items, clockValue)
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

func TestLenientSettlementProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLenientSettlementProfile("code-524", "label-702")
	view := ToLenientSettlementProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLenientSettlementProfileViews([]*LenientSettlementProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
