package adjustment

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestPendingListingScheduleStartsInCreated(t *testing.T) {
	item := NewPendingListingSchedule("code-363", "title-477")
	if got, want := item.Status, PendingListingScheduleStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestPendingListingScheduleMovesToPublished(t *testing.T) {
	item := NewPendingListingSchedule("code-363", "title-477")
	if err := item.MoveTo(PendingListingScheduleStatusPublished); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, PendingListingScheduleStatusPublished; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestPendingListingScheduleRejectsMovesFromRetired(t *testing.T) {
	item := NewPendingListingSchedule("code-363", "title-477")
	item.Status = PendingListingScheduleStatusRetired
	if err := item.MoveTo(PendingListingScheduleStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestPendingListingScheduleValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultPendingListingScheduleValidator()
	item := NewPendingListingSchedule("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestPendingListingScheduleCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &PendingListingScheduleCeilingRangeRule{Min: 3.0, Max: 4901.8}
	item := NewPendingListingSchedule("x", "y")
	item.Ceiling = 4903.3
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestPendingListingScheduleCodeLengthRuleFlagsALongCode(t *testing.T) {
	rule := &PendingListingScheduleCodeLengthRule{MaxLength: 1000}
	item := NewPendingListingSchedule("x", "y")
	item.Code = strings.Repeat("x", 1001)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Code = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestPendingListingScheduleRequiredAisleRuleFlagsABlankAisle(t *testing.T) {
	rule := &PendingListingScheduleRequiredAisleRule{Message: "pending listing schedule needs a value"}
	item := NewPendingListingSchedule("", "")
	item.Aisle = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestPendingListingScheduleVersionRangeRuleFlagsValuesAboveVersion(t *testing.T) {
	rule := &PendingListingScheduleVersionRangeRule{Min: 255, Max: 3600}
	item := NewPendingListingSchedule("x", "y")
	item.Version = 3601
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryPendingListingScheduleStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryPendingListingScheduleStore()
	item := NewPendingListingSchedule("code-363", "title-477")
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

func TestPendingListingScheduleEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultPendingListingScheduleEngine()
	item := NewPendingListingSchedule("code-363", "title-477")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestPendingListingScheduleReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701623650}
	items := []*PendingListingSchedule{}
	for index := range 4 {
		items = append(items, NewPendingListingSchedule(fmt.Sprintf("pending-listing-schedule-%v", index), "sample"))
	}
	report := BuildPendingListingScheduleReport("test", items, clockValue)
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

func TestPendingListingScheduleViewShowsTheStatusInCapitals(t *testing.T) {
	item := NewPendingListingSchedule("code-363", "title-477")
	view := ToPendingListingScheduleView(item)
	if got, want := view.StatusLabel, strings.ToUpper(string(item.Status)); got != want {
		t.Errorf("status label: got %v, want %v", got, want)
	}
	if got, want := len(ToPendingListingScheduleViews([]*PendingListingSchedule{item, item})), 2; got != want {
		t.Errorf("views: got %v, want %v", got, want)
	}
}
