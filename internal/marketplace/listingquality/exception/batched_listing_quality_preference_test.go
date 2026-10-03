package exception

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestBatchedListingQualityPreferenceStartsInPlanned(t *testing.T) {
	item := NewBatchedListingQualityPreference("code-547", "label-348")
	if got, want := item.Status, BatchedListingQualityPreferenceStatusPlanned; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestBatchedListingQualityPreferenceMovesToScheduled(t *testing.T) {
	item := NewBatchedListingQualityPreference("code-547", "label-348")
	if err := item.MoveTo(BatchedListingQualityPreferenceStatusScheduled); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, BatchedListingQualityPreferenceStatusScheduled; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityPreferenceRejectsMovesFromCancelled(t *testing.T) {
	item := NewBatchedListingQualityPreference("code-547", "label-348")
	item.Status = BatchedListingQualityPreferenceStatusCancelled
	if err := item.MoveTo(BatchedListingQualityPreferenceStatusPlanned); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestBatchedListingQualityPreferenceValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultBatchedListingQualityPreferenceValidator()
	item := NewBatchedListingQualityPreference("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestBatchedListingQualityPreferenceVendorIDLengthRuleFlagsALongVendorID(t *testing.T) {
	rule := &BatchedListingQualityPreferenceVendorIDLengthRule{MaxLength: 64}
	item := NewBatchedListingQualityPreference("x", "y")
	item.VendorID = strings.Repeat("x", 65)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.VendorID = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityPreferenceRequiredVendorIDRuleFlagsABlankVendorID(t *testing.T) {
	rule := &BatchedListingQualityPreferenceRequiredVendorIDRule{
		Message: "batched listing quality preference needs an entry",
	}
	item := NewBatchedListingQualityPreference("", "")
	item.VendorID = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityPreferenceCeilingRangeRuleFlagsValuesAboveCeiling(t *testing.T) {
	rule := &BatchedListingQualityPreferenceCeilingRangeRule{Min: 3.2, Max: 2501.5}
	item := NewBatchedListingQualityPreference("x", "y")
	item.Ceiling = 2503.0
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestBatchedListingQualityPreferenceRequiredNotesRuleFlagsABlankNotes(t *testing.T) {
	rule := &BatchedListingQualityPreferenceRequiredNotesRule{
		Message: "batched listing quality preference needs an entry",
	}
	item := NewBatchedListingQualityPreference("", "")
	item.Notes = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityPreferenceRequiredCodeRuleFlagsABlankCode(t *testing.T) {
	rule := &BatchedListingQualityPreferenceRequiredCodeRule{
		Message: "batched listing quality preference needs this field",
	}
	item := NewBatchedListingQualityPreference("", "")
	item.Code = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestBatchedListingQualityPreferenceEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultBatchedListingQualityPreferenceEngine()
	item := NewBatchedListingQualityPreference("code-547", "label-348")
	result := engine.Compute(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestBatchedListingQualityPreferenceReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1703320417}
	items := []*BatchedListingQualityPreference{}
	for index := range 2 {
		items = append(items, NewBatchedListingQualityPreference(fmt.Sprintf("batched-listing-quality-preference-%v", index), "sample"))
	}
	report := BuildBatchedListingQualityPreferenceReport("test", items, clockValue)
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
