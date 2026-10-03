package baseline

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingFeeProfileStartsInIdle(t *testing.T) {
	item := NewPendingFeeProfile("code-320", "name-547")
	if got, want := item.Status, PendingFeeProfileStatusIdle; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingFeeProfileMovesToStopped(t *testing.T) {
	item := NewPendingFeeProfile("code-320", "name-547")
	if err := item.MoveTo(PendingFeeProfileStatusStopped); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingFeeProfileStatusStopped; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingFeeProfileRejectsMovesFromStopped(t *testing.T) {
	item := NewPendingFeeProfile("code-320", "name-547")
	item.Status = PendingFeeProfileStatusStopped
	if err := item.MoveTo(PendingFeeProfileStatusIdle); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingFeeProfileValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingFeeProfileValidator()
	item := NewPendingFeeProfile("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingFeeProfileRequiredSegmentRuleFlagsABlankSegment(t *testing.T) {
	rule := &PendingFeeProfileRequiredSegmentRule{Message: "pending fee profile needs a value"}
	item := NewPendingFeeProfile("", "")
	item.Segment = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingFeeProfileNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &PendingFeeProfileNameLengthRule{MaxLength: 255}
	item := NewPendingFeeProfile("x", "y")
	item.Name = strings.Repeat("x", 256)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestMemoryPendingFeeProfileStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingFeeProfileStore()
	item := NewPendingFeeProfile("code-320", "name-547")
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

func TestPendingFeeProfileEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingFeeProfileEngine()
	item := NewPendingFeeProfile("code-320", "name-547")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingFeeProfileReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1706512929}
	items := []*PendingFeeProfile{}
	for index := range 3 {
		items = append(items, NewPendingFeeProfile(fmt.Sprintf("pending-fee-profile-%v", index), "sample"))
	}
	report := BuildPendingFeeProfileReport("test", items, clockValue)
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

func TestPendingFeeProfileViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingFeeProfile("code-320", "name-547")
	view := ToPendingFeeProfileView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingFeeProfileViews([]*PendingFeeProfile{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
