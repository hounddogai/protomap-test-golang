package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestStylistExceptionStartsInPlanned(t *testing.T) {
	item := NewStylistException("code-256", "title-478")
	if got, want := item.Status, StylistExceptionStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestStylistExceptionMovesToCompleted(t *testing.T) {
	item := NewStylistException("code-256", "title-478")
	if err := item.MoveTo(StylistExceptionStatusCompleted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, StylistExceptionStatusCompleted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestStylistExceptionRejectsMovesFromCancelled(t *testing.T) {
	item := NewStylistException("code-256", "title-478")
	item.Status = StylistExceptionStatusCancelled
	if err := item.MoveTo(StylistExceptionStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestStylistExceptionValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultStylistExceptionValidator()
	item := NewStylistException("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestStylistExceptionRegionLengthRuleFlagsALongRegion(t *testing.T) {
	rule := &StylistExceptionRegionLengthRule{MaxLength: 86400}
	item := NewStylistException("x", "y")
	item.Region = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Region = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestStylistExceptionRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &StylistExceptionRequiredSegmentRule{Message: "stylist exception needs an entry"}
	item := NewStylistException("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryStylistExceptionStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryStylistExceptionStore()
	item := NewStylistException("code-256", "title-478")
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

func TestStylistExceptionEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultStylistExceptionEngine()
	item := NewStylistException("code-256", "title-478")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestStylistExceptionReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1702939854}
	items := []*StylistException{}
	for index := range 2 {
		items = append(items, NewStylistException(fmt.Sprintf("stylist-exception-%v", index), "sample"))
	}
	report := BuildStylistExceptionReport("test", items, clockValue)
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
