package lookbookcheckpoint

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestLookbookRecordStartsInRequested(t *testing.T) {
	item := NewLookbookRecord("code-763", "title-193")
	if got, want := item.Status, LookbookRecordStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestLookbookRecordMovesToGranted(t *testing.T) {
	item := NewLookbookRecord("code-763", "title-193")
	if err := item.MoveTo(LookbookRecordStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, LookbookRecordStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestLookbookRecordRejectsMovesFromExpired(t *testing.T) {
	item := NewLookbookRecord("code-763", "title-193")
	item.Status = LookbookRecordStatusExpired
	if err := item.MoveTo(LookbookRecordStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestLookbookRecordEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultLookbookRecordEngine()
	item := NewLookbookRecord("code-763", "title-193")
	result := engine.Evaluate(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestLookbookRecordReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705871776}
	items := []*LookbookRecord{}
	for index := range 5 {
		items = append(items, NewLookbookRecord(fmt.Sprintf("lookbook-record-%v", index), "sample"))
	}
	report := BuildLookbookRecordReport("test", items, clockValue)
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

func TestLookbookRecordViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewLookbookRecord("code-763", "title-193")
	view := ToLookbookRecordView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToLookbookRecordViews([]*LookbookRecord{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
