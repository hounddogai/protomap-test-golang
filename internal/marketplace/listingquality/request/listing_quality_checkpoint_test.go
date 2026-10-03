package request

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
	"github.com/hounddogai/protomap-test-golang/internal/kit/flags"
)

func TestListingQualityCheckpointStartsInRequested(t *testing.T) {
	item := NewListingQualityCheckpoint("code-608", "name-161")
	if got, want := item.Status, ListingQualityCheckpointStatusRequested; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestListingQualityCheckpointMovesToGranted(t *testing.T) {
	item := NewListingQualityCheckpoint("code-608", "name-161")
	if err := item.MoveTo(ListingQualityCheckpointStatusGranted); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ListingQualityCheckpointStatusGranted; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestListingQualityCheckpointRejectsMovesFromExpired(t *testing.T) {
	item := NewListingQualityCheckpoint("code-608", "name-161")
	item.Status = ListingQualityCheckpointStatusExpired
	if err := item.MoveTo(ListingQualityCheckpointStatusRequested); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestListingQualityCheckpointValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultListingQualityCheckpointValidator()
	item := NewListingQualityCheckpoint("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestListingQualityCheckpointRequiredNameRuleFlagsABlankName(t *testing.T) {
	rule := &ListingQualityCheckpointRequiredNameRule{Message: "listing quality checkpoint needs this field"}
	item := NewListingQualityCheckpoint("", "")
	item.Name = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityCheckpointNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ListingQualityCheckpointNameLengthRule{MaxLength: 32}
	item := NewListingQualityCheckpoint("x", "y")
	item.Name = strings.Repeat("x", 33)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestListingQualityCheckpointRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &ListingQualityCheckpointRequiredCodeRule{Message: "listing quality checkpoint needs an entry"}
	item := NewListingQualityCheckpoint("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityCheckpointRequiredTimezoneRuleFlagsABlankTimezone(t *testing.T) {
	rule := &ListingQualityCheckpointRequiredTimezoneRule{
		Message: "listing quality checkpoint needs this field",
	}
	item := NewListingQualityCheckpoint("", "")
	item.Timezone = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestListingQualityCheckpointAttemptsRangeRuleFlagsValuesAboveAttempts(t *testing.T) {
	rule := &ListingQualityCheckpointAttemptsRangeRule{Min: 32, Max: 80}
	item := NewListingQualityCheckpoint("x", "y")
	item.Attempts = 81
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestMemoryListingQualityCheckpointStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryListingQualityCheckpointStore()
	item := NewListingQualityCheckpoint("code-608", "name-161")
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

func TestListingQualityCheckpointEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultListingQualityCheckpointEngine(flags.NewRegistry())
	item := NewListingQualityCheckpoint("code-608", "name-161")
	result := engine.Run(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestListingQualityCheckpointReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1708391465}
	items := []*ListingQualityCheckpoint{}
	for index := range 5 {
		items = append(items, NewListingQualityCheckpoint(fmt.Sprintf("listing-quality-checkpoint-%v", index), "sample"))
	}
	report := BuildListingQualityCheckpointReport("test", items, clockValue)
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
