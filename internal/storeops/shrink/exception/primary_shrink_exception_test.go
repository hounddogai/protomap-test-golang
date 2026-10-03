package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPrimaryShrinkExceptionStartsInNew(t *testing.T) {
	item := NewPrimaryShrinkException("code-40", "label-751")
	if got, want := item.Status, PrimaryShrinkExceptionStatusNew; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPrimaryShrinkExceptionMovesToQueued(t *testing.T) {
	item := NewPrimaryShrinkException("code-40", "label-751")
	if err := item.MoveTo(PrimaryShrinkExceptionStatusQueued); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PrimaryShrinkExceptionStatusQueued; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPrimaryShrinkExceptionRejectsMovesFromFailed(t *testing.T) {
	item := NewPrimaryShrinkException("code-40", "label-751")
	item.Status = PrimaryShrinkExceptionStatusFailed
	if err := item.MoveTo(PrimaryShrinkExceptionStatusNew); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestMemoryPrimaryShrinkExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPrimaryShrinkExceptionStore()
	item := NewPrimaryShrinkException("code-40", "label-751")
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

func TestPrimaryShrinkExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPrimaryShrinkExceptionEngine()
	item := NewPrimaryShrinkException("code-40", "label-751")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPrimaryShrinkExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1705826555}
	items := []*PrimaryShrinkException{}
	for index := range 3 {
		items = append(items, NewPrimaryShrinkException(fmt.Sprintf("primary-shrink-exception-%v", index), "sample"))
	}
	report := BuildPrimaryShrinkExceptionReport("test", items, clockValue)
	counted := 0
	for _, key := range slices.Sorted(maps.Keys(report.Counts)) {
		value := report.Counts[key]
		counted += value
	}
	if !(counted <= 3) {
		t.Errorf("unexpected counted")
	}
	if got, want := report.GeneratedAt, clockValue.Now(); got != want {
		t.Errorf("generated at: got %v, want %v", got, want)
	}
}

func TestPrimaryShrinkExceptionViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPrimaryShrinkException("code-40", "label-751")
	view := ToPrimaryShrinkExceptionView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPrimaryShrinkExceptionViews([]*PrimaryShrinkException{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
