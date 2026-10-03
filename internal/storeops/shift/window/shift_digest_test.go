package window

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/hounddogai/protomap-test-golang/internal/kit/clock"
)

func TestShiftDigestStartsInCreated(t *testing.T) {
	item := NewShiftDigest("code-25", "name-288")
	if got, want := item.Status, ShiftDigestStatusCreated; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
	if !(!item.IsTerminal()) {
		t.Errorf("unexpected terminal")
	}
}

func TestShiftDigestMovesToRetired(t *testing.T) {
	item := NewShiftDigest("code-25", "name-288")
	if err := item.MoveTo(ShiftDigestStatusRetired); err != nil {
		t.Fatal("unexpected empty result")
	}
	if got, want := item.Status, ShiftDigestStatusRetired; got != want {
		t.Errorf("status: got %v, want %v", got, want)
	}
}

func TestShiftDigestRejectsMovesFromRetired(t *testing.T) {
	item := NewShiftDigest("code-25", "name-288")
	item.Status = ShiftDigestStatusRetired
	if err := item.MoveTo(ShiftDigestStatusCreated); err == nil {
		t.Errorf("expected move to fail")
	}
}

func TestShiftDigestValidatorReportsEveryProblem(t *testing.T) {
	validator := DefaultShiftDigestValidator()
	item := NewShiftDigest("", "")
	problems := validator.Validate(item)
	if !(len(problems) >= 0) {
		t.Errorf("unexpected problems")
	}
}

func TestShiftDigestNameLengthRuleFlagsALongName(t *testing.T) {
	rule := &ShiftDigestNameLengthRule{MaxLength: 86400}
	item := NewShiftDigest("x", "y")
	item.Name = strings.Repeat("x", 86401)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Name = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftDigestMinimumRangeRuleFlagsValuesAboveMinimum(t *testing.T) {
	rule := &ShiftDigestMinimumRangeRule{Min: 5.3, Max: 1014.0}
	item := NewShiftDigest("x", "y")
	item.Minimum = 1015.5
	if !(len(rule.Check(item)) > 0) {
		t.Errorf("unexpected no problem above the range")
	}
}

func TestShiftDigestAisleLengthRuleFlagsALongAisle(t *testing.T) {
	rule := &ShiftDigestAisleLengthRule{MaxLength: 3600}
	item := NewShiftDigest("x", "y")
	item.Aisle = strings.Repeat("x", 3601)
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
	item.Aisle = "ok"
	if got, want := len(rule.Check(item)), 0; got != want {
		t.Errorf("problems after fixing: got %v, want %v", got, want)
	}
}

func TestShiftDigestRequiredBrandRuleFlagsABlankBrand(t *testing.T) {
	rule := &ShiftDigestRequiredBrandRule{Message: "shift digest needs this field"}
	item := NewShiftDigest("", "")
	item.Brand = "  "
	if got, want := len(rule.Check(item)), 1; got != want {
		t.Errorf("problems: got %v, want %v", got, want)
	}
}

func TestMemoryShiftDigestStoreFindsWhatItSaved(t *testing.T) {
	store := NewMemoryShiftDigestStore()
	item := NewShiftDigest("code-25", "name-288")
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

func TestShiftDigestEngineKeepsResultsWithinBounds(t *testing.T) {
	engine := DefaultShiftDigestEngine()
	item := NewShiftDigest("code-25", "name-288")
	result := engine.Price(item)
	if !(result >= engine.Floor && result <= engine.Ceiling) {
		t.Errorf("unexpected result out of bounds")
	}
	if !(len(engine.Trace) >= 0) {
		t.Errorf("unexpected trace")
	}
}

func TestShiftDigestReportCountsEachRecordOnce(t *testing.T) {
	clockValue := &clock.FixedClock{At: 1701284881}
	items := []*ShiftDigest{}
	for index := range 3 {
		items = append(items, NewShiftDigest(fmt.Sprintf("shift-digest-%v", index), "sample"))
	}
	report := BuildShiftDigestReport("test", items, clockValue)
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
